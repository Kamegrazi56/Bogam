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

from . import banque_flotte, config, construction, decouverte_vie, depense, expeditions, ferrailleur, fonctionnalites, import_export, jeu, lancement, planning, recherche, recherche_vie, regroupement, reglages
from . import journal as journal_commun
from .rapport import Enregistreur

LARGEUR, HAUTEUR = 1280, 720
INTERVALLE_SAUVEGARDE = 60  # secondes
DUREE_LANCEMENT = 600  # on cherche pendant 10 minutes après l'ouverture du navigateur, puis on abandonne
APRES_CLIC = 8  # secondes d'attente après un clic : la page change (lobby, puis liste « Vos comptes », puis le jeu)
CLICS_MAX = 4  # au-delà, on s'arrête plutôt que de cliquer sans fin
CONFIRMATION = 15  # on revérifie avant de conclure à une perte (une erreur passagère ne doit pas déclencher de relance)
RELANCES_MAX = 3  # relances automatiques par fenêtre ; au-delà, Bogam s'arrête (une autre connexion occupe peut-être le jeu)
RELANCES_FENETRE = 3600  # secondes
RETOUR_APRES_ECHEC = 60  # après un échec, nouvel essai au bout de ce délai (au plus : jamais plus long que le délai réglé)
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
        self._relances: list[float] = []  # instants (monotonic) des relances automatiques récentes
        self._lecture_demandee = False  # l'utilisateur a demandé de lire ses planètes (Réglages → Constructions)
        self._lecture_vie_demandee = False  # idem pour les recherches de formes de vie (Réglages → Recherches formes de vie)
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
            self._relances = []
            fonctionnalites.reinitialiser_suivi()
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
                self._lancer(self._boucle_expeditions(self._contexte))
                self._lancer(self._boucle_recherche(self._contexte))
                self._lancer(self._boucle_recherche_vie(self._contexte))
                self._lancer(self._boucle_decouverte_vie(self._contexte))
                self._lancer(self._boucle_import_export(self._contexte))
                self._lancer(self._boucle_ferrailleur(self._contexte))
                self._lancer(self._boucle_banque_flotte(self._contexte))
                self._lancer(self._boucle_securite_banque(self._contexte))
                self._lancer(self._boucle_regroupement(self._contexte))
                self._lancer(self._boucle_surveillance(self._contexte))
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
        Sans le lancement automatique allumé (Réglages → Fonctionnalités), rien n'est ouvert.
        Le lancement du serveur dans le lobby est ensuite fait par `_boucle_lancement`.
        Renvoie True si le navigateur a été ouvert.
        """
        if not fonctionnalites.actif("lancement") or not reglages.serveur() or not config.fichier_session().exists():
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
        if not fonctionnalites.actif("lancement"):
            self.lancement_etat = "Lancement automatique éteint (Réglages → Fonctionnalités) : rien n'est lancé."
            return
        self.lancement_etat = f"Lancement automatique du serveur « {nom} » : en attente de la connexion au lobby."
        fin = time.monotonic() + DUREE_LANCEMENT
        clics = 0
        en_pause = False
        while self._contexte is contexte and contexte is not None and time.monotonic() < fin and clics < CLICS_MAX:
            await asyncio.sleep(fonctionnalites.delai("lancement"))
            page = self._page
            if self._contexte is not contexte or page is None or page.is_closed():
                continue
            if not planning.en_marche():  # bouton sur Off ou hors planning : aucun clic, et le temps de recherche ne s'use pas
                en_pause = True
                fin = time.monotonic() + DUREE_LANCEMENT
                self.lancement_etat = f"Bot en pause ({planning.raison_pause()}) : le serveur « {nom} » sera lancé à la reprise."
                continue
            if en_pause:
                en_pause = False
                self.lancement_etat = f"Lancement automatique du serveur « {nom} » : en attente de la connexion au lobby."
            if self.hote_jeu:  # un univers est ouvert : c'est fini (ou il l'était déjà, ouvert à la main)
                self.lancement_etat = f"Serveur « {nom} » lancé automatiquement." if clics else ""
                if clics:
                    journal_commun.ajouter("Lancement du serveur", f"Serveur « {nom} » lancé automatiquement : le jeu est ouvert.")
                return
            with contextlib.suppress(Exception):
                if urlsplit(page.url).hostname != urlsplit(reglages.url_lobby()).hostname:
                    continue
            if await lancement.lancer(page, nom):
                clics += 1
                self.lancement_etat = f"Clic {clics} sur « Jouer » pour « {nom} » : en attente de l'ouverture du jeu."
                journal_commun.ajouter("Lancement du serveur", f"Clic {clics} sur « Jouer » pour le serveur « {nom} ».")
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

    # --- session de jeu : surveillance et relance automatique ---------------------

    async def session_jeu_perdue(self, hote: str) -> bool | None:
        """True : le jeu renvoie vers le lobby (session perdue). False : session valide. None : on ne sait pas.

        OBSERVÉ (28/11/2026) : session perdue → le serveur de jeu répond « 302 » avec un en-tête `location` vers
        le lobby (`lobby.ogame.gameforge.com`). Une erreur réseau ou un code 5xx ne prouve rien : None.
        """
        try:
            statut, entetes, _ = await self.requete("GET", construction.adresse_page(hote, "overview"), {}, b"")
        except Exception:
            return None
        if 300 <= statut < 400:
            lieu = urlsplit(entetes.get("location", "")).hostname or ""
            return bool(lieu) and not jeu.hote_valide(lieu)
        return False if statut == 200 else None

    async def _boucle_surveillance(self, contexte) -> None:
        """Si le jeu était ouvert et que la session est perdue (ex. inactivité), relance le serveur réglé.

        Ne fait rien sans « Serveur à lancer » dans les réglages, ni si la surveillance ou le lancement
        automatique est éteint (Réglages → Fonctionnalités) : la relance passe par le lancement."""
        while self._contexte is contexte and contexte is not None:
            attente = fonctionnalites.delai("surveillance")  # tiré au hasard dans l'intervalle réglé
            fonctionnalites.planifier("surveillance", attente)
            await self._attendre_sauf_forcage("surveillance", attente, contexte)
            fonctionnalites.consommer_forcage("surveillance")
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or not reglages.serveur():
                continue
            if not (fonctionnalites.actif("surveillance") and fonctionnalites.actif("lancement")):
                continue
            if not planning.en_marche():  # bouton sur Off ou hors planning : on ne touche pas au jeu
                continue
            verdict = await self.session_jeu_perdue(hote)
            if verdict is not True:
                fonctionnalites.noter_passage(
                    "surveillance", "session valide" if verdict is False else "état de la session inconnu (réponse du jeu illisible)"
                )
                continue
            await asyncio.sleep(CONFIRMATION)
            if self._contexte is not contexte or await self.session_jeu_perdue(hote) is not True:
                fonctionnalites.noter_passage("surveillance", "fausse alerte, session valide")
                continue
            fonctionnalites.noter_passage("surveillance", "session perdue : relance du serveur")
            await self.relancer(contexte)

    async def _attendre_sauf_forcage(self, fonction_id: str, attente: float, contexte) -> None:
        """Attend `attente` secondes, mais s'arrête dès que « Forcer le passage » est demandé (ou que le navigateur est fermé)."""
        fin = time.monotonic() + attente
        while self._contexte is contexte and not fonctionnalites.forcage_demande(fonction_id) and (reste := fin - time.monotonic()) > 0:
            await asyncio.sleep(min(1.0, reste))

    async def relancer(self, contexte) -> bool:
        """Retourne au lobby et refait le lancement du serveur. Renvoie False si la relance est refusée (trop fréquente)."""
        nom = reglages.serveur()
        maintenant = time.monotonic()
        self._relances = [t for t in self._relances if maintenant - t < RELANCES_FENETRE]
        if len(self._relances) >= RELANCES_MAX:
            self.hote_jeu = None  # plus de surveillance tant que le navigateur n'est pas rouvert
            self.lancement_etat = (
                f"Session de jeu perdue, mais Bogam l'a déjà relancée {RELANCES_MAX} fois en {RELANCES_FENETRE // 3600} h : "
                "il s'arrête pour ne pas se disputer le jeu avec une autre connexion (la vôtre ?). "
                "Fermez puis rouvrez le navigateur de cet onglet pour recommencer."
            )
            construction.noter("Session de jeu perdue : relance refusée (trop de relances en 1 h).", "Surveillance de la session")
            return False
        self._relances.append(maintenant)
        self.hote_jeu = None  # le lancement attend que le jeu se rouvre
        self.lancement_etat = f"Session de jeu perdue : relance automatique n°{len(self._relances)} du serveur « {nom} »."
        construction.noter(f"Session de jeu perdue : relance automatique n°{len(self._relances)} du serveur « {nom} ».", "Surveillance de la session")
        page = self._page
        if page is None or page.is_closed():
            return False
        try:
            await page.goto(reglages.url_lobby(), wait_until="commit", timeout=30000)
        except Exception:
            pass  # la boucle de lancement réessaie tant que le lobby n'est pas affiché
        await self._boucle_lancement(contexte)
        return True

    def demander_lecture(self) -> bool:
        """Demande la lecture des planètes et bâtiments. Faux si le jeu n'est pas ouvert dans le navigateur."""
        if not (self.actif and self.hote_jeu):
            return False
        self._lecture_demandee = True
        construction.etat_lecture["texte"] = "Lecture demandée : elle démarre dans quelques secondes."
        return True

    def demander_lecture_vie(self) -> bool:
        """Demande la lecture des recherches de formes de vie. Faux si le jeu n'est pas ouvert dans le navigateur."""
        if not (self.actif and self.hote_jeu):
            return False
        self._lecture_vie_demandee = True
        recherche_vie.etat_lecture["texte"] = "Lecture demandée : elle démarre dans quelques secondes."
        return True

    async def _contexte_jeu(self):
        """Un second contexte avec la même session : le travail automatique n'utilise pas l'écran de l'utilisateur."""
        etat = await self._contexte.storage_state()
        return await self._navigateur.new_context(
            locale="fr-FR", viewport={"width": LARGEUR, "height": HAUTEUR}, storage_state=etat
        )

    async def _boucle_constructions(self, contexte) -> None:
        """Lecture des planètes à la demande, puis constructions automatiques (si l'interrupteur est allumé)."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            lecture = self._lecture_demandee
            # Les passages automatiques attendent que le bot ait le droit d'agir ; une lecture demandée à la main passe toujours.
            forcee = fonctionnalites.forcage_demande("constructions")  # bouton « Forcer le passage » : on n'attend pas le délai
            if not lecture and ((time.monotonic() < prochain and not forcee) or not construction.planetes_a_gerer() or not planning.en_marche()):
                continue
            async with self._verrou_construction:
                self._lecture_demandee = False
                if not lecture:
                    fonctionnalites.consommer_forcage("constructions")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    if lecture:
                        construction.etat_lecture["en_cours"] = True
                        n = await construction.lire_tout(secondaire, hote)
                        construction.etat_lecture["texte"] = f"{n} planète(s) lue(s) dans le jeu."
                        construction.noter(f"Lecture des planètes : {n} planète(s).")
                    else:
                        lancees = await construction.passage(secondaire, hote)
                        fonctionnalites.noter_passage("constructions", f"{lancees} construction(s) lancée(s)")
                except construction.SessionPerdue:
                    echec = True
                    if not lecture:
                        fonctionnalites.noter_passage("constructions", "session de jeu perdue, rien fait")
                    construction.etat_lecture["texte"] = "Session de jeu perdue : en attente de la relance automatique."
                    construction.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    construction.etat_lecture["texte"] = f"La lecture ou le passage a échoué ({type(erreur).__name__})."
                    construction.noter(f"Échec ({type(erreur).__name__} : {motif}) : rien n'a été cassé, nouvel essai plus tard.")
                    if not lecture:
                        fonctionnalites.noter_passage("constructions", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    construction.etat_lecture["en_cours"] = False
                    attente = fonctionnalites.delai("constructions")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("constructions", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_expeditions(self, contexte) -> None:
        """Expéditions automatiques (si l'interrupteur est allumé, une flotte et des planètes de départ sont réglées).

        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            forcee = fonctionnalites.forcage_demande("expeditions")  # bouton « Forcer le passage » : on n'attend pas le délai
            if (time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("expeditions") or not expeditions.a_lancer() or not planning.en_marche():
                continue
            async with self._verrou_construction:
                fonctionnalites.consommer_forcage("expeditions")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    envoyees = await expeditions.passage(secondaire, hote)
                    fonctionnalites.noter_passage("expeditions", f"{envoyees} expédition(s) envoyée(s)")
                except construction.SessionPerdue:
                    echec = True
                    fonctionnalites.noter_passage("expeditions", "session de jeu perdue, rien fait")
                    expeditions.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    expeditions.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    fonctionnalites.noter_passage("expeditions", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    attente = fonctionnalites.delai("expeditions")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("expeditions", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_recherche(self, contexte) -> None:
        """Recherches automatiques (si l'interrupteur est allumé, des objectifs et des planètes sont réglés).

        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            forcee = fonctionnalites.forcage_demande("recherche")  # bouton « Forcer le passage » : on n'attend pas le délai
            if (time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("recherche") or not recherche.a_lancer() or not planning.en_marche():
                continue
            async with self._verrou_construction:
                fonctionnalites.consommer_forcage("recherche")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    lancees = await recherche.passage(secondaire, hote)
                    fonctionnalites.noter_passage("recherche", f"{lancees} recherche(s) lancée(s)")
                except construction.SessionPerdue:
                    echec = True
                    fonctionnalites.noter_passage("recherche", "session de jeu perdue, rien fait")
                    recherche.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    recherche.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    fonctionnalites.noter_passage("recherche", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    attente = fonctionnalites.delai("recherche")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("recherche", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_decouverte_vie(self, contexte) -> None:
        """Envoi automatique de vaisseaux d'exploration (si l'interrupteur est allumé).

        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            forcee = fonctionnalites.forcage_demande("decouverte_vie")  # bouton « Forcer le passage » : on n'attend pas le délai
            if ((time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("decouverte_vie")
                    or not decouverte_vie.a_lancer() or not planning.en_marche()):
                continue
            async with self._verrou_construction:
                fonctionnalites.consommer_forcage("decouverte_vie")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    envoyes = await decouverte_vie.passage(secondaire, hote)
                    fonctionnalites.noter_passage("decouverte_vie", f"{envoyes} vaisseau(x) d'exploration envoyé(s)")
                except construction.SessionPerdue:
                    echec = True
                    fonctionnalites.noter_passage("decouverte_vie", "session de jeu perdue, rien fait")
                    decouverte_vie.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    decouverte_vie.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    fonctionnalites.noter_passage("decouverte_vie", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    attente = fonctionnalites.delai("decouverte_vie")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("decouverte_vie", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_import_export(self, contexte) -> None:
        """Paiement de l'offre Import / export et récupération de l'objet (si l'interrupteur est allumé).

        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            forcee = fonctionnalites.forcage_demande("import_export")  # bouton « Forcer le passage » : on n'attend pas le délai
            if ((time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("import_export")
                    or not import_export.a_lancer() or not planning.en_marche()):
                continue
            async with self._verrou_construction:
                fonctionnalites.consommer_forcage("import_export")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    recuperes = await import_export.passage(secondaire, hote)
                    fonctionnalites.noter_passage("import_export", f"{recuperes} objet(s) récupéré(s)")
                except construction.SessionPerdue:
                    echec = True
                    fonctionnalites.noter_passage("import_export", "session de jeu perdue, rien fait")
                    import_export.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    import_export.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    fonctionnalites.noter_passage("import_export", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    attente = fonctionnalites.delai("import_export")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("import_export", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_ferrailleur(self, contexte) -> None:
        """Ferraillage des vaisseaux au-delà du nombre à garder (si l'interrupteur est allumé).

        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            forcee = fonctionnalites.forcage_demande("ferrailleur")  # bouton « Forcer le passage » : on n'attend pas le délai
            if ((time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("ferrailleur")
                    or not ferrailleur.a_lancer() or not planning.en_marche()):
                continue
            async with self._verrou_construction:
                fonctionnalites.consommer_forcage("ferrailleur")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    ferrailles = await ferrailleur.passage(secondaire, hote)
                    fonctionnalites.noter_passage("ferrailleur", f"{ferrailles} vaisseau(x) ferraillé(s)")
                except construction.SessionPerdue:
                    echec = True
                    fonctionnalites.noter_passage("ferrailleur", "session de jeu perdue, rien fait")
                    ferrailleur.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    ferrailleur.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    fonctionnalites.noter_passage("ferrailleur", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    attente = fonctionnalites.delai("ferrailleur")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("ferrailleur", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_banque_flotte(self, contexte) -> None:
        """Renvoi de la flotte « banque » de lune en lune dès qu'elle est arrivée (si l'interrupteur est allumé).

        Peut tourner même hors des plages du planning (réglage de sa page) ; le bouton On/Off du bandeau l'arrête toujours.
        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            forcee = fonctionnalites.forcage_demande("banque_flotte")  # bouton « Forcer le passage » : on n'attend pas le délai
            if ((time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("banque_flotte")
                    or not banque_flotte.a_lancer() or not planning.autorise(fonctionnalites.hors_planning("banque_flotte"))):
                continue
            async with self._verrou_construction:
                fonctionnalites.consommer_forcage("banque_flotte")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    envoyees = await banque_flotte.passage(secondaire, hote)
                    fonctionnalites.noter_passage("banque_flotte", f"{envoyees} flotte(s) renvoyée(s)")
                except construction.SessionPerdue:
                    echec = True
                    fonctionnalites.noter_passage("banque_flotte", "session de jeu perdue, rien fait")
                    banque_flotte.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    banque_flotte.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    fonctionnalites.noter_passage("banque_flotte", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    attente = fonctionnalites.delai("banque_flotte")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("banque_flotte", attente)
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_regroupement(self, contexte) -> None:
        """Regroupement des ressources vers la banque (GRAZI-93) : envois des transporteurs des planètes, au bon moment, puis à quai.
        Même boucle pour la dépense des ressources de la banque pour les constructions (GRAZI-94).

        Suit l'interrupteur et le planning de la banque. Partage le verrou des constructions (jamais deux travaux automatiques en même
        temps sur la même session) ; ne bloque jamais le départ d'urgence de la banque (voir `regroupement`). Dès que la banque peut
        repartir (ou qu'elle devrait être arrivée et n'est pas encore vue), un passage de la banque suit tout de suite."""
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if (self._contexte is not contexte or not hote or self._verrou_construction.locked() or not fonctionnalites.actif("banque_flotte")
                    or not planning.autorise(fonctionnalites.hors_planning("banque_flotte")) or not (regroupement.a_faire() or depense.a_faire())):
                continue
            async with self._verrou_construction:
                secondaire = None
                try:
                    secondaire = await self._contexte_jeu()
                    r = banque_flotte.reglage()
                    cherchees = regroupement.arrivees_a_verifier(r)
                    envois, liberee = await regroupement.passage(secondaire, hote)
                    if envois:
                        fonctionnalites.noter_passage("banque_flotte", f"regroupement : {envois} envoi(s) de transporteurs")
                    envois_dep, liberee_dep = await depense.passage(secondaire, hote)  # GRAZI-94 : dépense pour les constructions
                    if envois_dep:
                        fonctionnalites.noter_passage("banque_flotte", f"dépense : {envois_dep} envoi(s) de vaisseaux de la banque")
                    liberee = liberee or liberee_dep
                    if liberee or cherchees:
                        regroupement.noter_verification(cherchees)
                        envoyees = await banque_flotte.passage(secondaire, hote)
                        if envoyees:
                            fonctionnalites.noter_passage("banque_flotte", f"{envoyees} flotte(s) renvoyée(s)")
                except construction.SessionPerdue:
                    banque_flotte._noter_si_change("regroupement-erreur", "Regroupement : session de jeu perdue, la relance automatique s'en charge.")
                except Exception as erreur:  # on regardera de nouveau au prochain passage
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    banque_flotte._noter_si_change("regroupement-erreur", f"Regroupement : échec ({type(erreur).__name__} : {motif}), nouvel essai plus tard.")
                    await asyncio.sleep(RETOUR_APRES_ECHEC)
                else:
                    banque_flotte._derniere_decision.pop("regroupement-erreur", None)
                finally:
                    if secondaire is not None:
                        with contextlib.suppress(Exception):
                            await secondaire.close()

    async def _boucle_securite_banque(self, contexte) -> None:
        """Sécurité de la banque (GRAZI-91) : tant qu'elle est à quai, regarder toutes les 20 à 40 s si sa lune est attaquée et, si oui, la renvoyer tout de suite.

        Ne prend PAS le verrou des constructions : l'attaque est prioritaire sur tout le reste (seul l'envoi de la banque est
        protégé, par le verrou de `banque_flotte`). Rien n'est lu tant que la banque n'est pas à quai."""
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(banque_flotte.delai_surveillance())
            hote = self.hote_jeu
            if (self._contexte is not contexte or not hote or not fonctionnalites.actif("banque_flotte")
                    or not planning.autorise(fonctionnalites.hors_planning("banque_flotte")) or not banque_flotte.a_surveiller()):
                continue
            try:
                parties = await banque_flotte.surveiller(contexte, hote, self._contexte_jeu)
                if parties:
                    fonctionnalites.noter_passage("banque_flotte", f"{parties} flotte(s) partie(s) en urgence (attaque annoncée)")
                banque_flotte._derniere_decision.pop("surveillance-erreur", None)
            except construction.SessionPerdue:
                banque_flotte._noter_si_change("surveillance-erreur", "Session de jeu perdue pendant la surveillance des attaques : la relance automatique s'en charge.")
            except Exception as erreur:  # on regardera de nouveau dans quelques secondes
                motif = (str(erreur).splitlines() or [""])[0][:120]
                banque_flotte._noter_si_change("surveillance-erreur", f"Surveillance des attaques : échec ({type(erreur).__name__} : {motif}), nouvel essai dans quelques secondes.")

    async def _boucle_recherche_vie(self, contexte) -> None:
        """Lecture des recherches de formes de vie à la demande, puis lancement automatique (si l'interrupteur est allumé).

        Partage le verrou des constructions : jamais deux travaux automatiques en même temps sur la même session."""
        prochain = 0.0  # instant (monotonic) du prochain passage : le premier a lieu tout de suite
        while self._contexte is contexte and contexte is not None:
            await asyncio.sleep(VEILLE_CONSTRUCTION)
            hote = self.hote_jeu
            if self._contexte is not contexte or not hote or self._verrou_construction.locked():
                continue
            lecture = self._lecture_vie_demandee
            # Les passages automatiques attendent que le bot ait le droit d'agir ; une lecture demandée à la main passe toujours.
            forcee = fonctionnalites.forcage_demande("recherche_vie")  # bouton « Forcer le passage » : on n'attend pas le délai
            if not lecture and ((time.monotonic() < prochain and not forcee) or not fonctionnalites.actif("recherche_vie")
                                or not recherche_vie.a_lancer() or not planning.en_marche()):
                continue
            async with self._verrou_construction:
                self._lecture_vie_demandee = False
                if not lecture:
                    fonctionnalites.consommer_forcage("recherche_vie")
                secondaire = None
                echec = False
                try:
                    secondaire = await self._contexte_jeu()
                    if lecture:
                        recherche_vie.etat_lecture["en_cours"] = True
                        n = await recherche_vie.lire_tout(secondaire, hote)
                        recherche_vie.etat_lecture["texte"] = f"{n} planète(s) lue(s) dans le jeu."
                        recherche_vie.noter(f"Lecture des recherches : {n} planète(s).")
                    else:
                        lancees = await recherche_vie.passage(secondaire, hote)
                        fonctionnalites.noter_passage("recherche_vie", f"{lancees} recherche(s) lancée(s)")
                except construction.SessionPerdue:
                    echec = True
                    if not lecture:
                        fonctionnalites.noter_passage("recherche_vie", "session de jeu perdue, rien fait")
                    recherche_vie.etat_lecture["texte"] = "Session de jeu perdue : en attente de la relance automatique."
                    recherche_vie.noter("Session de jeu perdue : rien n'a été fait, la relance automatique s'en charge.")
                except Exception as erreur:  # on réessaiera au prochain passage
                    echec = True
                    motif = (str(erreur).splitlines() or [""])[0][:120]
                    recherche_vie.etat_lecture["texte"] = f"La lecture ou le passage a échoué ({type(erreur).__name__})."
                    recherche_vie.noter(f"Échec ({type(erreur).__name__} : {motif}) : nouvel essai plus tard.")
                    if not lecture:
                        fonctionnalites.noter_passage("recherche_vie", f"échec ({type(erreur).__name__}), nouvel essai plus tard")
                finally:
                    recherche_vie.etat_lecture["en_cours"] = False
                    attente = fonctionnalites.delai("recherche_vie")  # tiré au hasard dans l'intervalle réglé
                    attente = min(attente, RETOUR_APRES_ECHEC) if echec else attente
                    prochain = time.monotonic() + attente
                    fonctionnalites.planifier("recherche_vie", attente)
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
