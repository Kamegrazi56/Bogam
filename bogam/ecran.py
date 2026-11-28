"""Onglet « Écran » : un navigateur visible depuis l'interface web, que l'on peut piloter à la main.

Fonctionnement : un Chromium (sans fenêtre) reste ouvert dans le conteneur. Ses images
sont envoyées en continu à la page web (WebSocket), et les clics, touches et molette
faits sur l'image sont rejoués dans ce navigateur.

La session (`session.json`, dans /data) est chargée au démarrage, puis ENREGISTRÉE de nouveau :
toutes les minutes tant que le navigateur est ouvert, et à sa fermeture. Une connexion faite ici
est donc conservée, y compris après un redémarrage du conteneur. Le fichier est lisible
uniquement par son propriétaire (0600). On n'écrase jamais une session par un navigateur
qui n'a aucun cookie Gameforge (déconnecté).
"""
import asyncio
import base64
import contextlib
import json
import os
import time
import weakref
from urllib.parse import urlsplit

from playwright.async_api import async_playwright

from . import config, construction, jeu, lancement, reglages
from .rapport import Enregistreur

LARGEUR, HAUTEUR = 1280, 720
INTERVALLE_SAUVEGARDE = 60  # secondes
INTERVALLE_LANCEMENT = 3  # secondes entre deux recherches du serveur dans le lobby
DUREE_LANCEMENT = 600  # on cherche pendant 10 minutes après l'ouverture du navigateur, puis on abandonne
APRES_CLIC = 8  # secondes d'attente après un clic : la page change (lobby, puis liste « Vos comptes », puis le jeu)
CLICS_MAX = 4  # au-delà, on s'arrête plutôt que de cliquer sans fin
INTERVALLE_CONSTRUCTION = 300  # secondes entre deux passages des constructions automatiques
VEILLE_CONSTRUCTION = 15  # secondes entre deux regards pour savoir s'il y a quelque chose à faire
BOUTONS = {"left", "right", "middle"}
MODIFICATEURS = (("ctrl", "Control"), ("alt", "Alt"), ("meta", "Meta"))
TOUCHES_MODIFICATEURS = {"Shift", "Control", "Alt", "Meta", "AltGraph", "CapsLock", "Dead"}


def _entier(valeur, minimum: int, maximum: int) -> int:
    return max(minimum, min(maximum, int(valeur)))


class Ecran:
    def __init__(self) -> None:
        self.erreur = ""
        self.lancement_etat = ""  # ce que fait le lancement automatique du serveur (affiché dans l'onglet)
        self.hote_jeu: str | None = None  # serveur de l'univers vu dans le navigateur (ex. s288-fr…)
        self.rapport = Enregistreur()  # ce que le navigateur contacte (sans rien de secret)
        self._verrou = asyncio.Lock()  # démarrer / arrêter
        self._verrou_page = asyncio.Lock()  # changement de page suivie
        self._suivies: weakref.WeakSet = weakref.WeakSet()
        self._pw = None
        self._navigateur = None
        self._contexte = None
        self._page = None
        self._cdp = None
        self._abonnes: set[asyncio.Queue] = set()
        self._taches: set[asyncio.Task] = set()
        self._lecture_demandee = False  # l'utilisateur a demandé de lire ses planètes (Réglages → Constructions)
        self._verrou_construction = asyncio.Lock()  # une lecture ou un passage à la fois

    @property
    def actif(self) -> bool:
        return self._navigateur is not None and self._navigateur.is_connected()

    # --- cycle de vie -----------------------------------------------------------

    async def demarrer(self) -> None:
        async with self._verrou:
            if self.actif:
                return
            await self._nettoyer()
            self.erreur = ""
            self.rapport.effacer()
            self.hote_jeu = None
            self.lancement_etat = ""
            try:
                self._pw = await async_playwright().start()
                self._navigateur = await self._pw.chromium.launch(headless=True)
                options = {"locale": "fr-FR", "viewport": {"width": LARGEUR, "height": HAUTEUR}}
                if config.fichier_session().exists():
                    options["storage_state"] = str(config.fichier_session())
                self._contexte = await self._navigateur.new_context(**options)
                self._lancer(self._boucle_sauvegarde(self._contexte))
                self._lancer(self._boucle_lancement(self._contexte))
                self._lancer(self._boucle_constructions(self._contexte))
                # Le jeu s'ouvre dans un nouvel onglet : on suit toujours le dernier ouvert.
                self._contexte.on("page", lambda page: (self._suivre_reseau(page), self._lancer(self._activer(page))))
                self._contexte.on("response", lambda r: self._lancer(self._noter_reponse(r)))
                page = await self._contexte.new_page()
                self._suivre_reseau(page)
                await self._activer(page)
                await page.goto(reglages.url_lobby(), wait_until="commit", timeout=30000)
            except Exception as erreur:  # le message est affiché à l'utilisateur
                self.erreur = f"Impossible d'ouvrir l'écran : {type(erreur).__name__}."
                await self._nettoyer()

    async def demarrer_apres_redemarrage(self) -> bool:
        """Au démarrage de Bogam : ouvre le navigateur tout seul si l'on est connecté ET qu'un serveur est réglé.

        « Connecté » = une session Gameforge a été enregistrée (voir `sauvegarder_session`).
        Le lancement du serveur dans le lobby est ensuite fait par `_boucle_lancement`.
        Renvoie True si le navigateur a été ouvert.
        """
        if not reglages.serveur() or not config.fichier_session().exists():
            return False
        await self.demarrer()
        return self.actif

    async def arreter(self) -> None:
        async with self._verrou:
            await self.sauvegarder_session()  # avant de fermer : la connexion faite ici est gardée
            await self._nettoyer()
            self.erreur = ""

    async def sauvegarder_session(self) -> bool:
        """Écrit les cookies du navigateur dans `session.json`. Renvoie True si écrit."""
        contexte = self._contexte
        if contexte is None:
            return False
        try:
            etat = await contexte.storage_state()
            if not any(str(c.get("domain", "")).lstrip(".").endswith("gameforge.com") for c in etat.get("cookies", [])):
                return False  # navigateur déconnecté : on garde l'ancienne session
            chemin = config.fichier_session()
            temporaire = chemin.with_name(chemin.name + ".tmp")
            temporaire.write_text(json.dumps(etat), encoding="utf-8")
            os.chmod(temporaire, 0o600)
            os.replace(temporaire, chemin)  # écriture atomique
            return True
        except Exception:
            return False  # une sauvegarde ratée ne doit jamais gêner le navigateur

    async def _boucle_sauvegarde(self, contexte) -> None:
        """Toutes les minutes tant que ce navigateur est ouvert (un arrêt brutal du conteneur ne perd presque rien)."""
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(INTERVALLE_SAUVEGARDE)
            if self._contexte is contexte:
                await self.sauvegarder_session()

    async def _boucle_lancement(self, contexte) -> None:
        """Si un serveur est réglé : dès que le navigateur est sur le lobby et connecté, clique sur « Jouer ».

        Sur le vrai lobby il faut DEUX clics : « Jouer » de l'accueil ouvre la liste « Vos comptes », puis le
        « Jouer » de la ligne du serveur ouvre le jeu. On répète donc jusqu'à voir le jeu ouvert."""
        nom = reglages.serveur()
        if not nom:
            return
        self.lancement_etat = f"Lancement automatique du serveur « {nom} » : en attente de la connexion au lobby."
        fin = time.monotonic() + DUREE_LANCEMENT
        clics = 0
        while self._contexte is contexte and contexte is not None and time.monotonic() < fin and clics < CLICS_MAX:
            await asyncio.sleep(INTERVALLE_LANCEMENT)
            page = self._page
            if self._contexte is not contexte or page is None or page.is_closed():
                continue
            if self.hote_jeu:  # un univers est ouvert : c'est fini (ou il l'était déjà, ouvert à la main)
                self.lancement_etat = f"Serveur « {nom} » lancé automatiquement." if clics else ""
                return
            with contextlib.suppress(Exception):
                if urlsplit(page.url).hostname != urlsplit(reglages.url_lobby()).hostname:
                    continue
            if await lancement.lancer(page, nom):
                clics += 1
                self.lancement_etat = f"Clic {clics} sur « Jouer » pour « {nom} » : en attente de l'ouverture du jeu."
                await asyncio.sleep(APRES_CLIC)
        if self._contexte is contexte:
            if clics:
                self.lancement_etat = (
                    f"« Jouer » a été cliqué {clics} fois pour le serveur « {nom} », mais le jeu ne s'est pas ouvert. "
                    "Regardez l'écran : le lancement s'est arrêté."
                )
            else:
                self.lancement_etat = (
                    f"Le serveur « {nom} » n'a pas été trouvé dans le lobby en {DUREE_LANCEMENT // 60} minutes "
                    "(pas connecté, nom différent, ou liste présentée autrement). Rien n'a été lancé."
                )

    def demander_lecture(self) -> bool:
        """Demande la lecture des planètes et bâtiments. Faux si le jeu n'est pas ouvert dans le navigateur."""
        if not (self.actif and self.hote_jeu):
            return False
        self._lecture_demandee = True
        construction.etat_lecture["texte"] = "Lecture demandée : elle démarre dans quelques secondes."
        return True

    async def _contexte_jeu(self):
        """Un second contexte avec la même session : le travail automatique n'utilise pas l'écran de l'utilisateur."""
        etat = await self._contexte.storage_state()
        return await self._navigateur.new_context(
            locale="fr-FR", viewport={"width": LARGEUR, "height": HAUTEUR}, storage_state=etat
        )

    async def _boucle_constructions(self, contexte) -> None:
        """Lecture des planètes à la demande, puis constructions automatiques (si l'interrupteur est allumé)."""
        dernier = -INTERVALLE_CONSTRUCTION
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            lecture = self._lecture_demandee
            if not lecture and (time.monotonic() - dernier < INTERVALLE_CONSTRUCTION or not construction.planetes_a_gerer()):
                continue
            async with self._verrou_construction:
                self._lecture_demandee = False
                secondaire = None
                try:
                    secondaire = await self._contexte_jeu()
                    if lecture:
                        construction.etat_lecture["en_cours"] = True
                        n = await construction.lire_tout(secondaire, hote)
                        construction.etat_lecture["texte"] = f"{n} planète(s) lue(s) dans le jeu."
                        construction.noter(f"Lecture des planètes : {n} planète(s).")
                    else:
                        await construction.passage(secondaire, hote)
                except Exception as erreur:  # on réessaiera au prochain passage
                    construction.etat_lecture["texte"] = f"La lecture ou le passage a échoué ({type(erreur).__name__})."
                    construction.noter(f"Échec ({type(erreur).__name__}) : rien n'a été cassé, nouvel essai plus tard.")
                finally:
                    construction.etat_lecture["en_cours"] = False
                    dernier = time.monotonic()
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _nettoyer(self) -> None:
        for file in list(self._abonnes):
            self._pousser(file, None)  # None = fin du flux
        self._page = self._cdp = self._contexte = None
        self.hote_jeu = None
        navigateur, pw = self._navigateur, self._pw
        self._navigateur = self._pw = None
        with contextlib.suppress(Exception):
            if navigateur:
                await navigateur.close()
        with contextlib.suppress(Exception):
            if pw:
                await pw.stop()

    def _lancer(self, coroutine) -> None:
        tache = asyncio.ensure_future(coroutine)
        self._taches.add(tache)
        tache.add_done_callback(self._taches.discard)

    # --- rapport technique ------------------------------------------------------

    def _suivre_reseau(self, page) -> None:
        page.on("websocket", lambda ws: self.rapport.noter_websocket(ws.url))
        page.on("framenavigated", lambda frame: self._navigation(frame.url))

    def _navigation(self, adresse: str) -> None:
        self.rapport.noter_navigation(adresse)
        with contextlib.suppress(Exception):
            hote = urlsplit(adresse).hostname
            if jeu.hote_valide(hote):
                self.hote_jeu = hote  # le jeu est ouvert dans le navigateur : on sait où relayer

    async def structure_lobby(self) -> str:
        """Section du rapport : comment la page actuelle est construite autour de « Jouer » et du serveur réglé."""
        lignes = ["", "## Structure de la page actuelle (autour de « Jouer » et du serveur réglé)"]
        lignes += await lancement.structure(self._page, reglages.serveur())
        return "\n".join(lignes) + "\n"

    async def requete(self, methode: str, adresse: str, entetes: dict, corps: bytes):
        """Envoie une requête au serveur de jeu avec la session du navigateur (mêmes cookies)."""
        if self._contexte is None:
            raise RuntimeError("navigateur fermé")
        reponse = await self._contexte.request.fetch(
            adresse, method=methode, headers=entetes, data=corps or None,
            max_redirects=0, fail_on_status_code=False, timeout=30000,
        )
        return reponse.status, dict(reponse.headers), await reponse.body()

    async def _noter_reponse(self, reponse) -> None:
        with contextlib.suppress(Exception):  # le rapport ne doit jamais gêner le navigateur
            requete = reponse.request
            self.rapport.noter_reponse(
                requete.method, requete.resource_type, reponse.url, reponse.status, await reponse.all_headers()
            )

    # --- page suivie et flux d'images -------------------------------------------

    async def _activer(self, page) -> None:
        """Suit `page` : ses images remplacent celles de la page précédente."""
        async with self._verrou_page:
            if page is self._page and self._cdp is not None:
                return
            if page.is_closed() or self._contexte is None:
                return
            ancien, self._cdp, self._page = self._cdp, None, page
            if ancien:
                with contextlib.suppress(Exception):
                    await ancien.send("Page.stopScreencast")
            if page not in self._suivies:
                self._suivies.add(page)
                page.on("close", lambda _: self._lancer(self._page_fermee(page)))
            cdp = await self._contexte.new_cdp_session(page)
            cdp.on("Page.screencastFrame", lambda image: self._image_recue(cdp, image))
            for essai in range(5):  # une page toute neuve peut ne pas être encore prête
                try:
                    await cdp.send(
                        "Page.startScreencast",
                        {"format": "jpeg", "quality": 60, "maxWidth": LARGEUR, "maxHeight": HAUTEUR},
                    )
                    break
                except Exception:
                    if essai == 4:
                        raise
                    await asyncio.sleep(0.3)
            self._cdp = cdp

    async def _page_fermee(self, page) -> None:
        if page is not self._page or self._contexte is None:
            return
        self._page = self._cdp = None
        restantes = [p for p in self._contexte.pages if not p.is_closed()]
        try:
            if restantes:
                await self._activer(restantes[-1])
            else:
                nouvelle = await self._contexte.new_page()
                await self._activer(nouvelle)
                await nouvelle.goto(reglages.url_lobby(), wait_until="commit", timeout=30000)
        except Exception:
            pass

    def _image_recue(self, cdp, image: dict) -> None:
        # Sans accusé de réception, Chromium n'envoie pas l'image suivante.
        self._lancer(self._accuser(cdp, image["sessionId"]))
        octets = base64.b64decode(image["data"])
        for file in list(self._abonnes):
            self._pousser(file, octets)

    @staticmethod
    async def _accuser(cdp, session_id: int) -> None:
        with contextlib.suppress(Exception):
            await cdp.send("Page.screencastFrameAck", {"sessionId": session_id})

    @staticmethod
    def _pousser(file: asyncio.Queue, element) -> None:
        """Met l'élément dans la file en jetant l'ancien s'il n'a pas été lu (on garde le plus récent)."""
        if file.full():
            with contextlib.suppress(asyncio.QueueEmpty):
                file.get_nowait()
        file.put_nowait(element)

    async def abonner(self) -> asyncio.Queue:
        file: asyncio.Queue = asyncio.Queue(maxsize=2)
        self._abonnes.add(file)
        # Une page immobile n'émet pas d'image : on en envoie une tout de suite.
        if self._page is not None:
            with contextlib.suppress(Exception):
                self._pousser(file, await self._page.screenshot(type="jpeg", quality=60))
        return file

    def desabonner(self, file: asyncio.Queue) -> None:
        self._abonnes.discard(file)

    # --- gestes de l'utilisateur ------------------------------------------------

    async def evenement(self, message: dict) -> None:
        """Rejoue un geste (souris, molette, touche, collage) dans le navigateur."""
        page = self._page
        if page is None or not isinstance(message, dict):
            return
        genre = message.get("type")
        try:
            if genre in ("souris_deplacer", "souris_appuyer", "souris_relacher"):
                await page.mouse.move(_entier(message["x"], 0, LARGEUR), _entier(message["y"], 0, HAUTEUR))
                bouton = message.get("bouton") if message.get("bouton") in BOUTONS else "left"
                if genre == "souris_appuyer":
                    await page.mouse.down(button=bouton)
                elif genre == "souris_relacher":
                    await page.mouse.up(button=bouton)
            elif genre == "molette":
                await page.mouse.wheel(_entier(message.get("dx", 0), -2000, 2000), _entier(message["dy"], -2000, 2000))
            elif genre == "touche":
                await self._touche(page, message)
            elif genre == "coller":
                texte = str(message.get("texte", ""))[:2000]
                if texte:
                    await page.keyboard.insert_text(texte)
        except (KeyError, TypeError, ValueError):
            return  # message mal formé : ignoré
        except Exception:
            return  # la page a pu se fermer ou changer pendant le geste

    @staticmethod
    async def _touche(page, message: dict) -> None:
        touche = str(message["touche"])[:32]
        if touche in TOUCHES_MODIFICATEURS or not touche:
            return
        modificateurs = [nom for cle, nom in MODIFICATEURS if message.get(cle)]
        if message.get("shift") and len(touche) > 1:
            modificateurs.append("Shift")  # ex. Maj+Tab (pour une lettre, la majuscule est déjà dans « touche »)
        if modificateurs:
            await page.keyboard.press("+".join([*modificateurs, touche]))
        elif len(touche) == 1:
            await page.keyboard.type(touche)  # lettre, chiffre, accent, espace…
        else:
            await page.keyboard.press(touche)  # Entrée, flèches, Retour arrière…


ecran = Ecran()


def decoder(texte: str):
    """Lit un message JSON du navigateur de l'utilisateur ; renvoie None s'il est illisible."""
    try:
        return json.loads(texte)
    except ValueError:
        return None
