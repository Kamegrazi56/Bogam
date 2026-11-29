import json
import os
import stat

import pytest
from fastapi.testclient import TestClient


@pytest.fixture()
def client(tmp_path, monkeypatch):
    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    from bogam import app as appli

    appli.statut.update(etat="inconnu", message="Pas encore de tentative de connexion.")
    return TestClient(appli.app), appli, tmp_path


def test_enregistrement_et_droits_du_fichier(client):
    c, _, dossier = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})
    fichier = dossier / "identifiants.json"
    assert fichier.exists()
    assert stat.S_IMODE(os.stat(fichier).st_mode) == 0o600


def test_le_mot_de_passe_n_est_jamais_affiche(client):
    c, _, _ = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})
    page = c.get("/").text
    assert "a@b.fr" in page
    assert "secret" not in page


def test_mot_de_passe_vide_garde_l_ancien(client):
    c, _, dossier = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})
    c.post("/identifiants", data={"email": "nouveau@b.fr", "mot_de_passe": ""})
    from bogam import config
    assert config.charger_identifiants() == {"email": "nouveau@b.fr", "mot_de_passe": "secret"}


def test_connexion_sans_identifiants(client):
    c, appli, _ = client
    c.post("/connexion")
    assert appli.statut["etat"] == "erreur"


def test_connexion_affiche_le_resultat(client, monkeypatch):
    c, appli, _ = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})

    async def faux(email, mdp):
        return appli.lobby.Resultat("captcha", "captcha demandé")

    monkeypatch.setattr(appli.lobby, "se_connecter", faux)
    c.post("/connexion")
    assert "captcha demandé" in c.get("/").text


def test_effacer(client):
    c, _, dossier = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})
    c.post("/identifiants/effacer")
    assert not (dossier / "identifiants.json").exists()


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_SITE"), reason="test réel : BOGAM_TEST_SITE=1")
def test_reel_compte_bidon_donne_captcha_ou_refus(tmp_path, monkeypatch):
    """Vrai appel au lobby avec un compte inexistant : on attend « captcha » ou « refuse », jamais « connecte »."""
    import asyncio
    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    from bogam import lobby
    r = asyncio.run(lobby.se_connecter("test-inexistant@example.invalid", "mot-de-passe-bidon"))
    print(r)
    assert r.etat in ("captcha", "refuse")


# --- Port interne 1020 et publication de l'image ---------------------------------

from pathlib import Path

RACINE = Path(__file__).resolve().parent.parent


def test_dockerfile_ecoute_sur_1020():
    texte = (RACINE / "Dockerfile").read_text()
    assert "EXPOSE 1020" in texte
    assert '"--host", "0.0.0.0", "--port", "1020"' in texte
    assert "8080" not in texte


def test_compose_image_seule_port_1020_et_volume_data():
    texte = (RACINE / "docker-compose.yml").read_text()
    assert "image: ghcr.io/kamegrazi56/bogam:latest" in texte
    assert "build:" not in texte
    assert '"1020:1020"' in texte
    assert "bogam-data:/data" in texte
    assert "8080" not in texte


def test_workflow_publie_sur_ghcr_depuis_main():
    texte = (RACINE / ".github" / "workflows" / "docker-publish.yml").read_text()
    assert "branches: [main]" in texte
    assert "ghcr.io/kamegrazi56/bogam" in texte
    assert "push: true" in texte
    assert "type=sha" in texte


# --- Onglet « Écran » ------------------------------------------------------------

import asyncio


@pytest.fixture()
def ecran_factice(client, monkeypatch):
    """Remplace le vrai navigateur par un faux, pour tester les pages et le flux."""
    c, appli, _ = client
    from bogam import ecran as module

    class Souris:
        def __init__(self, journal): self.j = journal
        async def move(self, x, y): self.j.append(("move", x, y))
        async def down(self, button): self.j.append(("down", button))
        async def up(self, button): self.j.append(("up", button))
        async def wheel(self, dx, dy): self.j.append(("wheel", dx, dy))

    class Clavier:
        def __init__(self, journal): self.j = journal
        async def type(self, t): self.j.append(("type", t))
        async def press(self, t): self.j.append(("press", t))
        async def insert_text(self, t): self.j.append(("insert", t))

    class Page:
        def __init__(self):
            self.journal = []
            self.mouse, self.keyboard = Souris(self.journal), Clavier(self.journal)
        async def screenshot(self, **_): return b"IMAGE-INITIALE"

    class Navigateur:
        def is_connected(self): return True

    faux = module.Ecran()
    faux._navigateur = Navigateur()
    faux._page = Page()
    monkeypatch.setattr(appli, "ecran", faux)
    return c, faux


def test_page_ecran_navigateur_ferme(client):
    c, _, _ = client
    page = c.get("/ecran").text
    assert "Ouvrir le navigateur" in page
    assert 'id="ecran"' not in page


def test_page_ecran_navigateur_ouvert_et_onglets(ecran_factice):
    c, _ = ecran_factice
    page = c.get("/ecran").text
    assert 'id="ecran"' in page and "Fermer le navigateur" in page
    assert 'href="/ecran"' in page and 'href="/"' in page  # l'onglet est dans le menu
    assert 'href="/ecran"' in c.get("/").text  # et aussi depuis l'accueil


def test_flux_refuse_si_navigateur_ferme(client):
    from starlette.websockets import WebSocketDisconnect
    c, _, _ = client
    with pytest.raises(WebSocketDisconnect):
        with c.websocket_connect("/ecran/flux") as ws:
            ws.receive_bytes()


def test_flux_envoie_une_image_et_rejoue_les_gestes(ecran_factice):
    c, faux = ecran_factice
    with c.websocket_connect("/ecran/flux") as ws:
        assert ws.receive_bytes() == b"IMAGE-INITIALE"
        ws.send_json({"type": "souris_appuyer", "x": 10, "y": 20, "bouton": "left"})
        ws.send_json({"type": "souris_relacher", "x": 10, "y": 20, "bouton": "left"})
        ws.send_json({"type": "molette", "dx": 0, "dy": 120})
        ws.send_json({"type": "touche", "touche": "a"})
        ws.send_json({"type": "touche", "touche": "Enter"})
        ws.send_json({"type": "touche", "touche": "a", "ctrl": True})
        ws.send_json({"type": "touche", "touche": "Tab", "shift": True})
        ws.send_json({"type": "touche", "touche": "Shift"})  # touche seule : ignorée
        ws.send_json({"type": "coller", "texte": "mon@mail"})
        ws.send_text("pas du json")  # ne doit pas casser la connexion
        ws.send_json({"type": "souris_deplacer", "x": 99999, "y": -5})  # borné à l'écran
        ws.send_json({"type": "souris_deplacer", "x": "abc", "y": 1})  # mal formé : ignoré
        ws.send_json({"type": "touche", "touche": "z"})  # dernier : sert de repère
        for _ in range(100):
            if ("type", "z") in faux._page.journal:
                break
            import time; time.sleep(0.02)
    assert faux._page.journal == [
        ("move", 10, 20), ("down", "left"),
        ("move", 10, 20), ("up", "left"),
        ("wheel", 0, 120),
        ("type", "a"), ("press", "Enter"), ("press", "Control+a"), ("press", "Shift+Tab"),
        ("insert", "mon@mail"),
        ("move", 1280, 0),
        ("type", "z"),
    ]


def test_images_envoyees_aux_abonnes_en_gardant_la_plus_recente():
    from bogam.ecran import Ecran

    class CdpFactice:
        def __init__(self): self.accuses = []
        async def send(self, nom, params): self.accuses.append(params["sessionId"])

    async def scenario():
        e, cdp = Ecran(), CdpFactice()
        file = await e.abonner()
        for i in range(5):
            e._image_recue(cdp, {"sessionId": i, "data": "QQ=="})  # "QQ==" = b"A"
        await asyncio.sleep(0.05)
        assert file.qsize() == 2  # pas d'accumulation si le navigateur de l'utilisateur est lent
        assert cdp.accuses == [0, 1, 2, 3, 4]  # chaque image est acquittée, sinon Chromium s'arrête

    asyncio.run(scenario())


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_ecran_clic_et_clavier(tmp_path, monkeypatch):
    """Vrai Chromium sur une page locale : une image arrive, un clic et la frappe agissent."""
    import base64
    from bogam import config
    from bogam.ecran import Ecran

    html = (
        "<body style='margin:0'><button id=b style='position:absolute;left:100px;top:100px;width:200px;height:80px'"
        " onclick=\"document.title='clic-ok'\">go</button>"
        "<input id=i style='position:absolute;left:100px;top:300px;width:300px' "
        "oninput=\"document.title='saisie:'+this.value\"></body>"
    )
    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    monkeypatch.setattr(config, "LOBBY_URL", "data:text/html;base64," + base64.b64encode(html.encode()).decode())

    async def scenario():
        e = Ecran()
        await e.demarrer()
        assert e.actif, e.erreur
        file = await e.abonner()
        image = await asyncio.wait_for(file.get(), 10)
        assert image[:2] == b"\xff\xd8"  # c'est bien un JPEG
        await e._page.wait_for_selector("#b")
        await e.evenement({"type": "souris_appuyer", "x": 150, "y": 130})
        await e.evenement({"type": "souris_relacher", "x": 150, "y": 130})
        assert await e._page.title() == "clic-ok"
        await e.evenement({"type": "souris_appuyer", "x": 150, "y": 310})
        await e.evenement({"type": "souris_relacher", "x": 150, "y": 310})
        for lettre in "a@é":
            await e.evenement({"type": "touche", "touche": lettre})
        await e.evenement({"type": "coller", "texte": "!"})
        assert await e._page.title() == "saisie:a@é!"
        # Le jeu s'ouvre dans un nouvel onglet : l'écran doit suivre ce nouvel onglet, puis revenir au premier.
        premiere = e._page
        autre = await e._contexte.new_page()
        for _ in range(50):
            if e._page is autre and e._cdp is not None:
                break
            await asyncio.sleep(0.1)
        assert e._page is autre
        await autre.close()
        for _ in range(50):
            if e._page is premiere and e._cdp is not None:
                break
            await asyncio.sleep(0.1)
        assert e._page is premiere
        await e.arreter()
        assert not e.actif
        fin = False
        for _ in range(5):  # quelques images en retard peuvent précéder le signal de fin
            if await asyncio.wait_for(file.get(), 5) is None:
                fin = True
                break
        assert fin  # le flux est bien signalé comme terminé

    asyncio.run(scenario())


# --- Réglages en champs à remplir --------------------------------------------------------


def _json(dossier, nom):
    import json
    return json.loads((dossier / "reglages" / nom).read_text(encoding="utf-8"))


def test_reglages_page_champs_et_valeurs_par_defaut(client):
    c, _, _ = client
    page = c.get("/reglages").text
    assert 'name="lobby_url"' in page and 'name="alias"' not in page  # une seule section à droite
    assert "https://lobby.ogame.gameforge.com/fr_FR/" in page
    page = c.get("/reglages?section=compte").text
    assert 'name="alias"' in page and 'value="Principal"' in page and 'name="lobby_url"' not in page
    assert "<textarea" not in page  # plus d'éditeur JSON


def test_reglages_menu_a_gauche_et_section_choisie(client):
    c, _, _ = client
    page = c.get("/reglages?section=compte").text
    assert 'href="/reglages?section=general"' in page and 'href="/reglages?section=compte"' in page
    assert page.count('aria-current="page"') == 1
    assert 'href="/reglages?section=compte" class="actif" aria-current="page"' in page
    inconnue = c.get("/reglages?section=nimporte")  # section inconnue : on affiche la première
    assert inconnue.status_code == 200 and 'name="lobby_url"' in inconnue.text


def test_reglages_apres_enregistrement_on_reste_sur_la_section(client):
    c, _, _ = client
    r = c.post("/reglages/compte", data={"alias": "Autre"}, follow_redirects=False)
    assert r.headers["location"] == "/reglages?section=compte&ok=enregistre"
    r = c.post("/reglages/compte/defaut", follow_redirects=False)
    assert r.headers["location"] == "/reglages?section=compte&ok=defaut"
    refus = c.post("/reglages/compte", data={"alias": "x" * 41})
    assert 'aria-current="page"' in refus.text and 'name="alias"' in refus.text


def test_reglages_enregistrement_valide(client):
    c, _, dossier = client
    r = c.post("/reglages/general", data={"lobby_url": " https://exemple.test/fr/ "}, follow_redirects=False)
    assert r.status_code == 303
    assert _json(dossier, "reglages.json")["lobby_url"] == "https://exemple.test/fr/"
    assert stat.S_IMODE(os.stat(dossier / "reglages" / "reglages.json").st_mode) == 0o600
    page = c.get("/reglages?section=general&ok=enregistre").text
    assert "Réglages enregistrés." in page and 'value="https://exemple.test/fr/"' in page
    c.post("/reglages/compte", data={"alias": "Mon compte"})
    assert _json(dossier, "compte_principal.json")["alias"] == "Mon compte"


def test_reglages_refus_garde_la_saisie_et_n_ecrase_rien(client):
    c, _, dossier = client
    c.post("/reglages/general", data={"lobby_url": "https://exemple.test/fr/"})
    r = c.post("/reglages/general", data={"lobby_url": "javascript:1"})
    assert r.status_code == 400
    assert "doit commencer par http://" in r.text and "Rien n'a été enregistré." in r.text
    assert 'value="javascript:1"' in r.text  # la saisie reste affichée
    assert _json(dossier, "reglages.json")["lobby_url"] == "https://exemple.test/fr/"


def test_reglages_champs_obligatoires_et_longueur(client):
    c, _, _ = client
    assert "obligatoire" in c.post("/reglages/general", data={"lobby_url": "  "}).text
    assert "obligatoire" in c.post("/reglages/compte", data={}).text
    r = c.post("/reglages/compte", data={"alias": "x" * 41})
    assert r.status_code == 400 and "40 caractères au plus" in r.text


def test_reglages_section_inconnue_et_champs_en_trop(client):
    c, _, dossier = client
    assert c.post("/reglages/inconnue", data={}).status_code == 404
    assert c.post("/reglages/inconnue/defaut").status_code == 404
    assert not (dossier / "identifiants.json").exists()


def test_reglages_garde_les_cles_inconnues_du_fichier(client):
    import json
    c, _, dossier = client
    c.get("/reglages")
    (dossier / "reglages" / "reglages.json").write_text('{"lobby_url": "https://a.test/", "autre": 5}', encoding="utf-8")
    c.post("/reglages/general", data={"lobby_url": "https://b.test/"})
    assert _json(dossier, "reglages.json") == {"lobby_url": "https://b.test/", "autre": 5}


def test_reglages_fichier_abime_donne_les_valeurs_par_defaut(client):
    c, _, dossier = client
    (dossier / "reglages").mkdir()
    (dossier / "reglages" / "reglages.json").write_text("{abime", encoding="utf-8")
    from bogam import config, reglages
    assert reglages.url_lobby() == config.LOBBY_URL
    assert c.get("/reglages").status_code == 200


def test_reglages_defaut_et_url_lobby_a_chaud(client):
    c, _, _ = client
    from bogam import config, reglages
    assert reglages.url_lobby() == config.LOBBY_URL  # pas de fichier : valeur par défaut
    c.post("/reglages/general", data={"lobby_url": "https://exemple.test/fr/"})
    assert reglages.url_lobby() == "https://exemple.test/fr/"  # pris en compte sans redémarrage
    r = c.post("/reglages/general/defaut", follow_redirects=False)
    assert r.status_code == 303 and reglages.url_lobby() == config.LOBBY_URL


def test_reglages_n_affiche_pas_les_identifiants(client):
    c, _, _ = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})
    page = c.get("/reglages").text
    assert "secret" not in page and "a@b.fr" not in page


# --- Rapport technique (sans rien de secret) -------------------------------------------------


def test_rapport_adresses_sans_valeurs_ni_jetons():
    from bogam.rapport import nettoyer_adresse
    a = nettoyer_adresse("https://s1-fr.ogame.gameforge.com/game/index.php?page=ingame&token=ABCSECRET&component=x#frag")
    assert a == "https://s1-fr.ogame.gameforge.com/game/index.php?component&page&token"
    assert "ABCSECRET" not in a and "frag" not in a
    b = nettoyer_adresse("https://x.test/api/users/0123456789abcdef0123456789abcdef/sessions")
    assert b == "https://x.test/api/users/:id/sessions"
    assert nettoyer_adresse("data:text/html;base64,SECRET") == "(data:)"


def test_rapport_cookies_nom_et_attributs_seulement():
    from bogam.rapport import cookie_sans_valeur
    ligne = "PHPSESSID=VALEURSECRETE; Domain=gameforge.com; Path=/; Secure; HttpOnly; SameSite=Strict; Max-Age=99"
    texte = cookie_sans_valeur(ligne)
    assert "VALEURSECRETE" not in texte and "Max-Age" not in texte
    assert texte == "PHPSESSID ; Domain=gameforge.com ; Path=/ ; Secure ; HttpOnly ; SameSite=Strict"


def test_rapport_complet_ne_contient_aucun_secret():
    from bogam.rapport import Enregistreur
    r = Enregistreur()
    assert r.vide
    r.noter_navigation("https://lobby.test/fr?jeton=SECRET1")
    r.noter_reponse(
        "GET", "document", "https://s1.test/game/index.php?page=a&tok=SECRET2", 200,
        {"X-Frame-Options": "SAMEORIGIN", "Content-Security-Policy": "script-src 'nonce-SECRET3' 'self'",
         "Set-Cookie": "sid=SECRET4; Path=/; Secure\nautre=SECRET5; SameSite=Lax", "Authorization": "Bearer SECRET6"},
    )
    r.noter_reponse("GET", "xhr", "https://s1.test/api/1/2", 302, {"Location": "https://s1.test/ailleurs?k=SECRET7"})
    r.noter_reponse("GET", "xhr", "https://s1.test/api/3/4", 200, {})
    r.noter_websocket("wss://chat.test/socket?auth=SECRET8")
    texte = r.texte()
    assert not r.vide
    for secret in ("SECRET1", "SECRET2", "SECRET3", "SECRET4", "SECRET5", "SECRET6", "SECRET7", "SECRET8"):
        assert secret not in texte
    assert "SAMEORIGIN" in texte and "sid ; Path=/ ; Secure" in texte and "autre ; SameSite=Lax" in texte
    assert "wss://chat.test/socket?auth" in texte and "/api/{n}/{n}" in texte and "×2" in texte
    r.effacer()
    assert r.vide


def test_rapport_route_texte_et_effacement(ecran_factice):
    c, faux = ecran_factice
    assert "Rien d'enregistré" in c.get("/ecran").text
    faux.rapport.noter_reponse("GET", "document", "https://s1.test/game/index.php?t=SECRET", 200, {})
    page = c.get("/ecran").text
    assert 'href="/ecran/rapport"' in page and "Effacer le rapport" in page
    r = c.get("/ecran/rapport")
    assert r.headers["content-type"].startswith("text/plain") and "SECRET" not in r.text
    assert "https://s1.test/game/index.php?t" in r.text
    assert c.post("/ecran/rapport/effacer", follow_redirects=False).status_code == 303
    assert "Rien d'enregistré" in c.get("/ecran").text


def test_rapport_plafond_de_memoire():
    from bogam.rapport import Enregistreur, MAX_CLES
    r = Enregistreur()
    for i in range(MAX_CLES + 200):
        r.noter_reponse("GET", "xhr", f"https://h.test/chemin-{i}x", 200, {})
    assert len(r._requetes) == MAX_CLES


# --- Onglet « Jeu » : relais vers le serveur de l'univers ------------------------------------

HOTE = "s288-fr.ogame.gameforge.com"


@pytest.fixture()
def jeu_factice(ecran_factice):
    """Faux navigateur connecté au jeu, qui enregistre ce que Bogam envoie au serveur de jeu."""
    c, faux = ecran_factice
    faux.hote_jeu = HOTE
    faux.appels = []
    faux.reponse = (200, {"Content-Type": "text/html; charset=utf-8", "Set-Cookie": "PHPSESSID=SECRET; Path=/",
                          "X-Frame-Options": "SAMEORIGIN", "Content-Security-Policy": "frame-ancestors 'none'",
                          "Content-Encoding": "gzip"},
                    f'<a href="https://{HOTE}/game/index.php?page=a">x</a><script src="https://{HOTE}:24490/socket.io/socket.io.js"></script>'.encode())

    async def requete(methode, adresse, entetes, corps):
        faux.appels.append((methode, adresse, entetes, corps))
        return faux.reponse

    faux.requete = requete
    return c, faux


def test_jeu_page_pas_prete_puis_prete(ecran_factice):
    c, faux = ecran_factice
    assert "Le jeu n'est pas prêt" in c.get("/jeu").text and "<iframe" not in c.get("/jeu").text
    faux.hote_jeu = HOTE
    page = c.get("/jeu").text
    assert '<iframe id="jeu"' in page and 'src="/game/index.php?page=ingame&amp;component=overview"' in page  # affiché dans l'onglet
    assert HOTE in page and 'href="/jeu"' in page and 'target="_blank"' in page  # lien de secours seulement


def test_jeu_hote_detecte_depuis_les_pages_visitees(ecran_factice):
    _, faux = ecran_factice
    faux._navigation("https://lobby.ogame.gameforge.com/fr_FR/hub")
    assert faux.hote_jeu is None
    faux._navigation("https://evil.example.com/game/index.php")
    assert faux.hote_jeu is None
    faux._navigation(f"https://{HOTE}/game/index.php?page=ingame")
    assert faux.hote_jeu == HOTE


def test_jeu_relais_page_sans_cookie_ni_interdiction_de_cadre(jeu_factice):
    c, faux = jeu_factice
    r = c.get("/game/index.php?page=ingame&component=overview", headers={"Cookie": "bogam=1", "Host": "serveur:1020"})
    assert r.status_code == 200
    methode, adresse, entetes, _ = faux.appels[0]
    assert (methode, adresse) == ("GET", f"https://{HOTE}/game/index.php?page=ingame&component=overview")
    assert "cookie" not in entetes and entetes["origin"] == f"https://{HOTE}"
    for interdit in ("set-cookie", "x-frame-options", "content-security-policy", "content-encoding"):
        assert interdit not in {k.lower() for k in r.headers}
    assert "SECRET" not in r.text
    assert 'href="http://serveur:1020/game/index.php?page=a"' in r.text  # adresse du jeu -> Bogam
    assert f"https://{HOTE}:24490/socket.io/socket.io.js" in r.text  # le temps réel reste direct


def test_jeu_relais_post_transmet_le_corps(jeu_factice):
    c, faux = jeu_factice
    faux.reponse = (200, {"Content-Type": "application/json"}, f'{{"u":"https:\\/\\/{HOTE}\\/game\\/b"}}'.encode())
    r = c.post("/game/index.php?action=x", content=b"a=1&b=2", headers={"Content-Type": "application/x-www-form-urlencoded", "X-Requested-With": "XMLHttpRequest", "Authorization": "Bearer SECRET"})
    methode, _, entetes, corps = faux.appels[0]
    assert methode == "POST" and corps == b"a=1&b=2"
    assert entetes["x-requested-with"] == "XMLHttpRequest" and "authorization" not in entetes
    assert r.json()["u"].startswith("http://testserver/game/b")


def test_jeu_redirection_reecrite(jeu_factice):
    c, faux = jeu_factice
    faux.reponse = (302, {"Location": f"https://{HOTE}/game/index.php?page=ingame&relogin=1"}, b"")
    r = c.get("/game/lobbylogin.php?id=1", follow_redirects=False)
    assert r.status_code == 302 and r.headers["location"] == "http://testserver/game/index.php?page=ingame&relogin=1"


def test_jeu_chemins_refuses_et_pas_d_autre_hote(jeu_factice):
    c, faux = jeu_factice
    for chemin in ("/game/../etc/passwd", "/game//evil.com/x", "/game/a%2e%2e/b", "/game/a%2Fb", "/game/a\\b"):
        assert c.get(chemin).status_code in (400, 404), chemin
    assert faux.appels == []
    assert c.get("/autre/chose").status_code == 404  # seuls /game /assets /cdn /headerCache sont relayés
    faux.hote_jeu = "evil.example.com"
    assert c.get("/game/index.php").status_code == 503 and faux.appels == []


def test_jeu_503_si_navigateur_ferme_et_502_si_le_jeu_ne_repond_pas(client, jeu_factice):
    c, faux = jeu_factice

    async def panne(*_):
        raise RuntimeError("boum")

    faux.requete = panne
    assert c.get("/game/index.php").status_code == 502
    faux.hote_jeu = None
    assert c.get("/game/index.php").status_code == 503


def test_jeu_chemin_avec_espace_encode_accepte(jeu_factice):
    c, faux = jeu_factice
    assert c.get("/cdn/img/Happy%20Day/all.jpg").status_code == 200
    assert faux.appels[0][1] == f"https://{HOTE}/cdn/img/Happy%20Day/all.jpg"


def test_jeu_ressources_binaires_non_modifiees(jeu_factice):
    c, faux = jeu_factice
    octets = bytes(range(256)) + HOTE.encode()
    faux.reponse = (200, {"Content-Type": "image/png"}, octets)
    assert c.get("/cdn/img/layout/pixel.png").content == octets


def test_jeu_taille_de_requete_limitee(jeu_factice):
    from bogam import jeu
    c, faux = jeu_factice
    r = c.post("/game/index.php", content=b"x", headers={"Content-Length": str(jeu.TAILLE_MAX_REQUETE + 1)})
    assert r.status_code in (413, 400) and faux.appels == []


# --- La connexion du navigateur de l'Écran est gardée -----------------------------------------


class _ContexteFaux:
    def __init__(self, cookies):
        self.cookies = cookies

    async def storage_state(self):
        return {"cookies": self.cookies, "origins": []}


def test_session_sauvegardee_en_0600_et_relue(ecran_factice):
    import asyncio, json
    from bogam import config
    c, faux = ecran_factice
    faux._contexte = _ContexteFaux([{"name": "pc_idt", "value": "VALEUR", "domain": ".gameforge.com", "path": "/"}])
    assert asyncio.run(faux.sauvegarder_session()) is True
    fichier = config.fichier_session()
    assert stat.S_IMODE(os.stat(fichier).st_mode) == 0o600
    assert json.loads(fichier.read_text(encoding="utf-8"))["cookies"][0]["name"] == "pc_idt"
    assert not fichier.with_name(fichier.name + ".tmp").exists()  # écriture atomique : pas de reste


def test_session_jamais_ecrasee_par_un_navigateur_deconnecte(ecran_factice):
    import asyncio
    from bogam import config
    c, faux = ecran_factice
    config.fichier_session().write_text('{"cookies": ["ancienne"]}', encoding="utf-8")
    faux._contexte = _ContexteFaux([])  # aucun cookie
    assert asyncio.run(faux.sauvegarder_session()) is False
    faux._contexte = _ContexteFaux([{"name": "x", "value": "y", "domain": "autre-site.com", "path": "/"}])
    assert asyncio.run(faux.sauvegarder_session()) is False
    assert "ancienne" in config.fichier_session().read_text(encoding="utf-8")


def test_session_sans_navigateur_ou_en_erreur_ne_plante_pas(ecran_factice):
    import asyncio
    c, faux = ecran_factice
    faux._contexte = None
    assert asyncio.run(faux.sauvegarder_session()) is False

    class Casse:
        async def storage_state(self):
            raise RuntimeError("boum")

    faux._contexte = Casse()
    assert asyncio.run(faux.sauvegarder_session()) is False


def test_fermeture_du_navigateur_sauvegarde_la_session(ecran_factice):
    from bogam import config
    c, faux = ecran_factice
    faux._contexte = _ContexteFaux([{"name": "pc_idt", "value": "V", "domain": ".gameforge.com", "path": "/"}])
    assert c.post("/ecran/arreter", follow_redirects=False).status_code == 303
    assert config.fichier_session().exists()


def test_sauvegarde_reguliere_s_arrete_quand_le_navigateur_est_ferme(ecran_factice, monkeypatch):
    import asyncio
    from bogam import config, ecran as module
    c, faux = ecran_factice
    monkeypatch.setattr(module, "INTERVALLE_SAUVEGARDE", 0.01)
    contexte = _ContexteFaux([{"name": "pc_idt", "value": "V", "domain": ".gameforge.com", "path": "/"}])
    faux._contexte = contexte

    async def scenario():
        tache = asyncio.ensure_future(faux._boucle_sauvegarde(contexte))
        await asyncio.sleep(0.1)
        assert config.fichier_session().exists()  # écrit par la boucle
        faux._contexte = None  # navigateur fermé
        await asyncio.wait_for(tache, timeout=1)  # la boucle se termine d'elle-même

    asyncio.run(scenario())


# --- Serveur lancé automatiquement (GRAZI-69) ------------------------------------------------


def test_reglages_champ_serveur_facultatif(client):
    c, _, dossier = client
    from bogam import reglages
    page = c.get("/reglages?section=compte").text
    assert 'name="serveur"' in page and reglages.serveur() == ""
    r = c.post("/reglages/compte", data={"alias": "Principal", "serveur": "  Andromeda "}, follow_redirects=False)
    assert r.status_code == 303 and reglages.serveur() == "Andromeda"
    assert _json(dossier, "compte_principal.json")["serveur"] == "Andromeda"
    # Vide : accepté (aucun lancement) ; trop long : refusé sans rien écraser.
    assert c.post("/reglages/compte", data={"alias": "Principal", "serveur": ""}, follow_redirects=False).status_code == 303
    assert reglages.serveur() == ""
    c.post("/reglages/compte", data={"alias": "Principal", "serveur": "Andromeda"})
    assert c.post("/reglages/compte", data={"alias": "Principal", "serveur": "x" * 61}).status_code == 400
    assert reglages.serveur() == "Andromeda"
    # Le champ alias, lui, reste obligatoire.
    assert c.post("/reglages/compte", data={"alias": "", "serveur": ""}).status_code == 400


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_lancement_clique_jouer_sur_la_bonne_ligne():
    """Vrai Chromium sur une page factice (structure SUPPOSÉE, pas celle du vrai lobby)."""
    from playwright.async_api import async_playwright
    from bogam import lancement

    html = (
        "<body>"
        "<div class=ligne><span>Andromeda</span><button onclick=\"document.title='A'\">Jouer</button></div>"
        "<div class=ligne><span>Bellatrix</span><button onclick=\"document.title='B'\">Jouer</button></div>"
        "<div class=ligne><span>Capella</span><a href='#' onclick=\"document.title='C'\">Jouer</a></div>"
        "<div class=ligne><span>Draco</span><button>Supprimer</button></div>"
        "</body>"
    )

    async def scenario():
        async with async_playwright() as p:
            nav = await p.chromium.launch(headless=True)
            try:
                page = await nav.new_page()
                await page.set_content(html)
                assert await lancement.lancer(page, "bellatrix") is True  # casse ignorée
                assert await page.title() == "B"  # pas la première ligne
                assert await lancement.lancer(page, "Capella") is True and await page.title() == "C"
                titre = await page.title()
                assert await lancement.lancer(page, "Inconnu") is False
                assert await lancement.lancer(page, "Draco") is False  # pas de bouton « Jouer » sur sa ligne
                assert await lancement.lancer(page, "Andro") is False  # nom exact seulement
                assert await lancement.lancer(page, "  ") is False
                assert await page.title() == titre  # rien d'autre n'a été cliqué
            finally:
                await nav.close()

    asyncio.run(scenario())


def _ecran_pour_lancement(monkeypatch, tmp_path, serveur, clics):
    from bogam import ecran as module, lancement, reglages

    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    monkeypatch.setattr(module.fonctionnalites, "delai", lambda _id: 0.01)  # attente très courte pour le test
    monkeypatch.setattr(module, "APRES_CLIC", 0.01)
    if serveur:
        reglages.enregistrer("compte", {"alias": "Principal", "serveur": serveur})

    class Page:
        url = reglages.url_lobby()
        def is_closed(self): return False

    e = module.Ecran()

    async def faux_lancer(page, nom):
        clics.append(nom)
        if len(clics) >= 2:  # introuvable au premier essai (pas encore connecté), trouvé au deuxième
            e.hote_jeu = "s288-fr.ogame.gameforge.com"  # le clic ouvre le jeu
            return True
        return False

    monkeypatch.setattr(lancement, "lancer", faux_lancer)
    e._contexte, e._page = object(), Page()
    return e


def test_lancement_automatique_attend_la_connexion_puis_clique(monkeypatch, tmp_path):
    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "Andromeda", clics)
    asyncio.run(e._boucle_lancement(e._contexte))
    assert clics == ["Andromeda", "Andromeda"] and "lancé automatiquement" in e.lancement_etat


def test_lancement_automatique_sans_serveur_ne_fait_rien(monkeypatch, tmp_path):
    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "", clics)
    asyncio.run(e._boucle_lancement(e._contexte))
    assert clics == [] and e.lancement_etat == ""


def test_lancement_automatique_abandonne_et_le_dit(monkeypatch, tmp_path):
    from bogam import ecran as module
    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "Andromeda", clics)
    monkeypatch.setattr(module, "DUREE_LANCEMENT", 0.2)
    monkeypatch.setattr(module.lancement, "lancer", lambda page, nom: _jamais(clics))
    asyncio.run(e._boucle_lancement(e._contexte))
    assert clics and "n'a pas été trouvé" in e.lancement_etat


async def _jamais(clics):
    clics.append("essai")
    return False


def test_lancement_automatique_ignore_si_le_jeu_est_deja_ouvert_ou_hors_lobby(monkeypatch, tmp_path):
    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "Andromeda", clics)
    e.hote_jeu = "s288-fr.ogame.gameforge.com"
    asyncio.run(e._boucle_lancement(e._contexte))
    assert clics == [] and e.lancement_etat == ""
    e2 = _ecran_pour_lancement(monkeypatch, tmp_path, "Andromeda", clics)
    e2._page.url = "https://autre.exemple/"
    from bogam import ecran as module
    monkeypatch.setattr(module, "DUREE_LANCEMENT", 0.1)
    asyncio.run(e2._boucle_lancement(e2._contexte))
    assert clics == []  # ailleurs que sur le lobby : aucun clic


# --- Lancement automatique au redémarrage du conteneur (GRAZI-70) -----------------------------


def _ecran_redemarrage(monkeypatch, tmp_path, serveur, session):
    from bogam import config, ecran as module, reglages

    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    if serveur:
        reglages.enregistrer("compte", {"alias": "Principal", "serveur": serveur})
    if session:
        config.fichier_session().write_text("{}", encoding="utf-8")
    e = module.Ecran()
    ouvertures = []

    async def faux_demarrer():
        ouvertures.append(1)

    monkeypatch.setattr(e, "demarrer", faux_demarrer)
    return e, ouvertures


@pytest.mark.parametrize("serveur,session,attendu", [
    ("Galileo", True, 1),   # connecté + serveur saisi : le navigateur s'ouvre
    ("", True, 0),          # pas de serveur : on ne fait rien
    ("Galileo", False, 0),  # pas connecté (aucune session) : on ne fait rien
    ("", False, 0),
])
def test_redemarrage_ouvre_le_navigateur_seulement_si_connecte_et_serveur_saisi(monkeypatch, tmp_path, serveur, session, attendu):
    e, ouvertures = _ecran_redemarrage(monkeypatch, tmp_path, serveur, session)
    asyncio.run(e.demarrer_apres_redemarrage())
    assert len(ouvertures) == attendu


def test_demarrage_de_l_application_declenche_la_reprise_et_survit_a_un_echec(client, monkeypatch):
    c, appli, _ = client
    appels = []

    class Faux:
        async def demarrer_apres_redemarrage(self):
            appels.append(1)
            raise RuntimeError("panne")

    monkeypatch.setattr(appli, "ecran", Faux())
    with TestClient(appli.app) as avec_cycle_de_vie:  # `with` : exécute le démarrage de l'application
        assert avec_cycle_de_vie.get("/").status_code == 200  # l'interface démarre malgré l'échec
    assert appels == [1]


# --- Lancement sur la vraie structure du lobby (GRAZI-70) -------------------------------------


def test_motif_nom_accepte_le_texte_reel_du_lobby_et_refuse_les_autres_noms():
    from bogam.lancement import motif_nom
    m = motif_nom("Galileo")
    assert m.search("Galileo – Joueurs : 827") and m.search("galileo") and m.search("Dernière partie Galileo – Joueurs : 827")
    assert m.search("Galileo - Joueurs : 827") and m.search("  Galileo  ")
    assert not m.search("Galileo 2 – Joueurs : 12")  # un autre serveur
    assert not m.search("Galileos – Joueurs : 5") and not m.search("NouveauGalileo – Joueurs : 5")
    assert not m.search("Andromeda – Joueurs : 827")


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_lancement_sur_la_structure_observee_du_lobby():
    """Vrai Chromium sur une page qui imite ce qui a été VU sur le lobby (bouton vert « Jouer » + « Dernière partie »)."""
    from playwright.async_api import async_playwright
    from bogam import lancement

    def page_lobby(dernier):
        return (
            "<body>"
            "<div class=gauche><a href='#' onclick=\"document.title='MAINTENANT'\">Jouer maintenant !</a></div>"
            "<div class=bloc><button onclick=\"document.title='JOUER'\">Jouer</button>"
            f"<div class=derniere><b>Dernière partie</b><small>{dernier}</small></div></div>"
            "<div class=news>Actualités : Galileo est en fête</div>"
            "</body>"
        )

    async def scenario():
        async with async_playwright() as p:
            nav = await p.chromium.launch(headless=True)
            try:
                page = await nav.new_page()
                await page.set_content(page_lobby("Galileo – Joueurs : 827"))
                assert await lancement.lancer(page, "Galileo") is True and await page.title() == "JOUER"
                await page.set_content(page_lobby("Galileo 2 – Joueurs : 12"))  # autre serveur
                assert await lancement.lancer(page, "Galileo") is False and await page.title() == ""
                await page.set_content(page_lobby("Andromeda – Joueurs : 40"))
                assert await lancement.lancer(page, "Galileo") is False and await page.title() == ""
                assert await lancement.lancer(page, "Andromeda") is True and await page.title() == "JOUER"
            finally:
                await nav.close()

    asyncio.run(scenario())


# --- Diagnostic de la structure du lobby (GRAZI-70) ------------------------------------------------


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_structure_decrit_jouer_et_le_serveur_sans_autre_texte():
    from playwright.async_api import async_playwright
    from bogam import lancement

    html = (
        "<body>"
        "<div class='panneau gauche'><p>Pseudo-SECRET-DU-JOUEUR</p></div>"
        "<div id=bloc class='bloc vert'><button class='btn principal'><span>Jouer</span></button>"
        "<div class=derniere><b>Dernière partie</b><small>Galileo</small><i> – Joueurs : 827</i></div></div>"
        "<a href='#'>Jouer maintenant !</a>"
        "<iframe srcdoc='<button>Jouer</button>'></iframe>"
        "</body>"
    )

    async def scenario():
        async with async_playwright() as p:
            nav = await p.chromium.launch(headless=True)
            try:
                page = await nav.new_page()
                await page.set_content(html)
                await page.wait_for_timeout(300)
                texte = "\n".join(await lancement.structure(page, "Galileo"))
                assert "page principale" in texte and "cadre intégré" in texte
                assert "Jouer « Jouer » (visible) : span < button.btn.principal < div#" not in texte  # id jamais exporté
                assert "span < button.btn.principal < div.bloc.vert" in texte  # la parenté du bouton
                assert "nom « Galileo » (visible) : small < div.derniere < div.bloc.vert" in texte
                assert "SECRET" not in texte and "827" not in texte and "maintenant" not in texte
            finally:
                await nav.close()

    asyncio.run(scenario())


def test_rapport_ajoute_la_structure_quand_le_navigateur_est_ouvert(ecran_factice, monkeypatch):
    c, faux = ecran_factice
    from bogam import lancement

    async def fausse_structure(page, nom):
        return ["- page principale : 1 élément(s) trouvé(s)"]

    monkeypatch.setattr(lancement, "structure", fausse_structure)
    r = c.get("/ecran/rapport").text
    assert "## Structure de la page actuelle" in r and "page principale : 1" in r


def test_rapport_reste_disponible_si_le_diagnostic_echoue(ecran_factice, monkeypatch):
    c, faux = ecran_factice
    from bogam import lancement

    async def panne(page, nom):
        raise RuntimeError("panne")

    monkeypatch.setattr(lancement, "structure", panne)
    r = c.get("/ecran/rapport")
    assert r.status_code == 200 and "# Rapport technique Bogam" in r.text


def test_rapport_sans_navigateur_n_a_pas_de_structure(client):
    c, _, _ = client
    assert "Structure de la page actuelle" not in c.get("/ecran/rapport").text


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_lancement_sur_la_structure_exacte_du_vrai_lobby():
    """Structure relevée par le rapport sur le vrai lobby : div.decoElementJoinGame > a > button « Jouer »
    (bouton DANS un lien) + button > span.serverDetails « Galileo – Joueurs : 827 »."""
    from playwright.async_api import async_playwright
    from bogam import lancement

    def lobby(*parties):
        blocs = "".join(
            "<div class='column colLeft'><div><div class=decoElement><div class=decoElementJoinGame>"
            f"<a href='#'><button class='button button-primary button-md' onclick=\"document.title='{cle}'\">Jouer</button></a>"
            f"<button class='button button-default button-md'><span class=serverDetails>{texte}</span></button>"
            "</div></div></div></div>"
            for cle, texte in parties
        )
        return f"<body><a href='#' onclick=\"document.title='MAINTENANT'\">Jouer maintenant !</a>{blocs}</body>"

    async def scenario():
        async with async_playwright() as p:
            nav = await p.chromium.launch(headless=True)
            try:
                page = await nav.new_page()
                await page.set_content(lobby(("G", "Galileo – Joueurs : 827")))
                assert await lancement.lancer(page, "Galileo") is True and await page.title() == "G"
                # Plusieurs blocs : chacun clique SON « Jouer », jamais celui d'un autre serveur.
                await page.set_content(lobby(("A", "Andromeda – Joueurs : 40"), ("G", "Galileo – Joueurs : 827")))
                assert await lancement.lancer(page, "Galileo") is True and await page.title() == "G"
                assert await lancement.lancer(page, "Andromeda") is True and await page.title() == "A"
                await page.set_content(lobby(("A", "Andromeda – Joueurs : 40")))
                assert await lancement.lancer(page, "Galileo") is False and await page.title() == ""
                await page.set_content(lobby(("G2", "Galileo 2 – Joueurs : 12")))
                assert await lancement.lancer(page, "Galileo") is False and await page.title() == ""
            finally:
                await nav.close()

    asyncio.run(scenario())


def test_lancement_en_deux_clics_hub_puis_liste_des_comptes(monkeypatch, tmp_path):
    """Vrai lobby : « Jouer » de l'accueil ouvre « Vos comptes », puis « Jouer » de la ligne ouvre le jeu."""
    from bogam import ecran as module, lancement
    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "Galileo", clics)

    async def faux_lancer(page, nom):
        clics.append(nom)
        if len(clics) == 3:  # 1 : pas connecté ; 2 : accueil → liste des comptes ; 3 : ligne du serveur → le jeu
            e.hote_jeu = "s288-fr.ogame.gameforge.com"
        return len(clics) >= 2

    monkeypatch.setattr(lancement, "lancer", faux_lancer)
    asyncio.run(e._boucle_lancement(e._contexte))
    assert len(clics) == 3 and e.lancement_etat == "Serveur « Galileo » lancé automatiquement."


def test_lancement_ne_dit_pas_lance_tant_que_le_jeu_n_est_pas_ouvert(monkeypatch, tmp_path):
    """Régression : un seul clic réussi (page « Vos comptes ») ne doit pas être annoncé comme « lancé »."""
    from bogam import ecran as module, lancement
    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "Galileo", clics)

    async def toujours_clique(page, nom):
        clics.append(nom)
        return True  # le clic réussit mais le jeu ne s'ouvre jamais

    monkeypatch.setattr(lancement, "lancer", toujours_clique)
    asyncio.run(e._boucle_lancement(e._contexte))
    assert len(clics) == module.CLICS_MAX  # s'arrête, ne clique pas sans fin
    assert "lancé automatiquement" not in e.lancement_etat and "le jeu ne s'est pas ouvert" in e.lancement_etat


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_lancement_sur_la_liste_vos_comptes_du_vrai_lobby():
    """Structure relevée sur /fr_FR/accounts : ReactTable, une ligne par compte avec sa cellule « Jouer »."""
    from playwright.async_api import async_playwright
    from bogam import lancement

    def ligne(nom, cle, classe):
        return (
            f"<div role=rowgroup class=rt-tr-group><div role=row class='rt-tr {classe}'>"
            f"<div role=gridcell class='rt-td server-name-cell'><div>{nom}</div></div>"
            f"<div role=gridcell class='rt-td'>171</div>"
            f"<div role=gridcell class='rt-td action-cell'><button class='btn btn-primary' "
            f"onclick=\"document.title='{cle}'\">Jouer</button></div></div></div>"
        )

    def page_comptes(*lignes, nouveaux=""):
        return (
            "<body><div class=ReactTable><div role=grid class=rt-table><div class=rt-tbody>"
            + "".join(ligne(*l) for l in lignes)
            + f"</div></div></div><div class=ReactTable><div class=rt-tbody>{nouveaux}</div></div></body>"
        )

    depart = "<div role=row class=rt-tr><div class='rt-td server-name-cell'><div>{}</div></div><div class='rt-td'><button>Départ</button></div></div>"

    async def scenario():
        async with async_playwright() as p:
            nav = await p.chromium.launch(headless=True)
            try:
                page = await nav.new_page()
                comptes = (("Galileo", "G", "-odd"), ("Xuange", "X", "-even"), ("Universe 301", "U", "-odd"))
                await page.set_content(page_comptes(*comptes))
                assert await lancement.lancer(page, "Galileo") is True and await page.title() == "G"
                assert await lancement.lancer(page, "Xuange") is True and await page.title() == "X"
                assert await lancement.lancer(page, "Universe 301") is True and await page.title() == "U"
                # Le même nom dans « Se lancer dans un nouvel univers » (bouton « Départ ») : on clique la ligne qui a « Jouer ».
                await page.set_content(page_comptes(*comptes, nouveaux=depart.format("Dawn")))
                assert await lancement.lancer(page, "Dawn") is False and await page.title() == ""
                await page.set_content(
                    "<body><div class=ReactTable>" + depart.format("Galileo") + "</div>"
                    + page_comptes(("Galileo", "G", "-odd"), ("Xuange", "X", "-even"))[6:]
                )
                assert await lancement.lancer(page, "Galileo") is True and await page.title() == "G"
            finally:
                await nav.close()

    asyncio.run(scenario())


# --- Constructions automatiques (GRAZI-75) -------------------------------------------------


def _bat(i, nom, niveau, statut="on", bouton=None):
    return {"id": i, "nom": nom, "niveau": niveau, "statut": statut, "bouton": statut == "on" if bouton is None else bouton}


def test_choisir_prend_le_premier_batiment_sous_l_objectif_et_constructible(client):
    from bogam import construction as c

    bats = [_bat("1", "Mine de métal", 47, "disabled"), _bat("2", "Mine de cristal", 39), _bat("4", "Centrale solaire", 0)]
    choix, _ = c.choisir(bats, {"1": 50, "2": 40, "4": 5}, ["1", "2", "4"], {"batiments": "libre"}, "batiments")
    assert choix["id"] == "2"  # la mine de métal n'est pas constructible (ressources) : on passe à la suivante


def test_choisir_ne_fait_rien_si_file_occupee_ou_inconnue(client):
    from bogam import construction as c

    bats = [_bat("2", "Mine de cristal", 39)]
    for etat in ("occupee", "inconnue"):
        assert c.choisir(bats, {"2": 40}, ["2"], {"batiments": etat}, "batiments")[0] is None
    assert c.choisir(bats, {"2": 40}, ["2"], {}, "batiments")[0] is None  # file absente = inconnue
    # la file « vie » n'est pas celle des bâtiments
    assert c.choisir(bats, {"2": 40}, ["2"], {"batiments": "occupee", "vie": "libre"}, "vie")[0]["id"] == "2"


def test_choisir_objectif_atteint_ou_absent(client):
    from bogam import construction as c

    bats = [_bat("2", "Mine de cristal", 40), _bat("4", "Centrale solaire", 3)]
    choix, raison = c.choisir(bats, {"2": 40}, ["2", "4"], {"batiments": "libre"}, "batiments")
    assert choix is None and "atteints" in raison
    assert c.choisir(bats, {"9": 10}, ["9"], {"batiments": "libre"}, "batiments")[0] is None  # absent de la page


def test_choisir_sans_ressources_attend(client):
    from bogam import construction as c

    bats = [_bat("2", "Mine de cristal", 39, "disabled")]
    choix, raison = c.choisir(bats, {"2": 40}, ["2"], {"batiments": "libre"}, "batiments")
    assert choix is None and "ressources" in raison


CATALOGUE_TEST = [{"cp": "111", "nom": "G3-399", "coord": "[3:399:15]", "batiments": [
    {"id": "1", "nom": "Mine de métal", "page": "supplies", "niveau": 47},
    {"id": "13106", "nom": "Centre d'assemblage", "page": "lfbuildings", "niveau": 5},
]}]


def test_objectifs_enregistres_et_relus(client):
    from bogam import construction as c

    c.enregistrer_catalogue(CATALOGUE_TEST)
    c.enregistrer_objectifs(True, {"niveau-111-1": "50", "niveau-111-13106": " ", "niveau-999-1": "10", "autre": "3"})
    assert c.objectifs() == {"actif": True, "planetes": {"111": {"1": 50}}}  # vide et inconnus ignorés
    assert c.planetes_a_gerer() == {"111": {"1": 50}}
    c.enregistrer_objectifs(False, {"niveau-111-1": "50"})
    assert c.planetes_a_gerer() == {}  # interrupteur éteint : rien à gérer


@pytest.mark.parametrize("mauvais", ["abc", "0", "-3", "201", "5.5", "1e3"])
def test_objectifs_refuses_n_ecrasent_rien(client, mauvais):
    from bogam import construction as c
    from bogam.reglages import ErreurReglages

    c.enregistrer_catalogue(CATALOGUE_TEST)
    c.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    with pytest.raises(ErreurReglages):
        c.enregistrer_objectifs(False, {"niveau-111-1": mauvais})
    assert c.objectifs() == {"actif": True, "planetes": {"111": {"1": 50}}}


def test_page_constructions_sans_lecture_et_avec_catalogue(client):
    c, _, _ = client
    page = c.get("/reglages?section=constructions").text
    assert "Constructions" in page and "Pas encore lu" not in page.replace("Le jeu doit", "")  # jeu fermé
    assert "disabled" in page  # le bouton de lecture est désactivé quand le jeu n'est pas ouvert
    from bogam import construction

    construction.enregistrer_catalogue(CATALOGUE_TEST)
    page = c.get("/reglages?section=constructions").text
    assert "G3-399" in page and "Mine de métal" in page and 'name="niveau-111-1"' in page and "Formes de vie" in page
    assert 'class="matrice"' in page and 'class="plus"' in page and ">+1<" in page  # tableau avec bouton +1


def test_enregistrement_constructions_par_la_page(client):
    c, _, dossier = client
    from bogam import construction

    construction.enregistrer_catalogue(CATALOGUE_TEST)
    r = c.post("/reglages/constructions", data={"actif": "1", "niveau-111-1": "55"}, follow_redirects=False)
    assert r.status_code == 303 and r.headers["location"] == "/reglages?section=constructions&ok=enregistre"
    assert construction.objectifs() == {"actif": True, "planetes": {"111": {"1": 55}}}
    assert 'value="55"' in c.get("/reglages?section=constructions").text
    refus = c.post("/reglages/constructions", data={"niveau-111-1": "zéro"})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text and 'value="zéro"' in refus.text
    assert construction.objectifs()["planetes"] == {"111": {"1": 55}}


def test_lecture_demandee_refusee_si_le_jeu_est_ferme(client):
    c, _, _ = client
    r = c.post("/reglages/constructions/lire", follow_redirects=False)
    assert r.headers["location"] == "/reglages?section=constructions&ok=jeu_ferme"
    assert "pas ouvert" in c.get(r.headers["location"]).text


def test_adresse_page_jeu(client):
    from bogam import construction as c

    assert c.adresse_page("s1-fr.ogame.gameforge.com", "facilities", "42") == \
        "https://s1-fr.ogame.gameforge.com/game/index.php?page=ingame&component=facilities&cp=42"
    assert c.adresse_page("h", "supplies").endswith("component=supplies")


PAGE_JEU_TEST = """
<body>
<ul id=planetList>
 <div class="smallplanet" id="planet-111"><a class="planetlink active" href="/game/index.php?page=ingame&component=supplies&cp=111">
   <span class="planet-name">G3-399</span><span class="planet-koords">[3:399:15]</span></a>
   <a class="moonlink" href="/game/index.php?page=ingame&component=supplies&cp=222"></a></div>
 <div class="smallplanet" id="planet-333"><a class="planetlink" href="/game/index.php?page=ingame&component=supplies&cp=333">
   <span class="planet-name">Colonie</span><span class="planet-koords">[2:179:15]</span></a></div>
</ul>
<div id=productionboxbuildingcomponent><table><tr><td class=idle>Aucun bâtiment en construction.</td></tr></table></div>
<div id=productionboxlfbuildingcomponent><table><tr><td>Centre en cours</td></tr></table></div>
<div id=technologies><ul class=icons>
 <li class="technology metalMine" data-technology="1" data-status="disabled" aria-label="Mine de métal"><span class=icon><span class=level data-value=47><span class=stockAmount>47</span></span></span></li>
 <li class="technology solarSatellite" data-technology="212" data-status="on" aria-label="Satellite solaire"><span class=icon><span class=level data-value=0><span class=stockAmount>0</span></span></span></li>
 <li class="technology solarPlant" data-technology="4" data-status="on" aria-label="Centrale électrique solaire"><span class=icon>
   <button class=upgrade onclick="document.title='clic4'"></button><span class=level data-value=0><span class=stockAmount>0</span></span></span></li>
</ul></div>
</body>
"""


@pytest.mark.skipif(not os.environ.get("BOGAM_TEST_NAVIGATEUR"), reason="test réel : BOGAM_TEST_NAVIGATEUR=1 (Chromium requis)")
def test_reel_lecture_de_page_et_planetes():
    """Vrai Chromium sur une page factice COPIÉE de la structure observée sur le vrai jeu (28/11/2026)."""
    from playwright.async_api import async_playwright
    from bogam import construction

    async def scenario():
        async with async_playwright() as p:
            nav = await p.chromium.launch(headless=True)
            try:
                page = await nav.new_page()
                await page.set_content(PAGE_JEU_TEST)
                planetes = await construction.lire_planetes(page)
                assert planetes == [
                    {"cp": "111", "nom": "G3-399", "coord": "[3:399:15]"},
                    {"cp": "333", "nom": "Colonie", "coord": "[2:179:15]"},
                ]  # la lune (cp=222) n'est pas une planète
                lu = await construction.lire_page(page)
                assert lu["files"] == {"batiments": "libre", "vie": "occupee"}
                assert lu["batiments"][0] == {"id": "1", "nom": "Mine de métal", "niveau": 47, "statut": "disabled", "bouton": False}
                assert [b["id"] for b in lu["batiments"]] == ["1", "4"]  # le satellite (212) est un vaisseau : écarté
                assert lu["batiments"][1]["bouton"] is True and lu["batiments"][1]["niveau"] == 0
                await page.set_content("<body></body>")
                assert (await construction.lire_page(page))["files"] == {"batiments": "inconnue", "vie": "inconnue"}
            finally:
                await nav.close()

    import asyncio
    asyncio.run(scenario())


def test_passage_clique_une_seule_fois_le_bon_bouton(client, monkeypatch):
    """Faux navigateur (sans Chromium) : vérifie l'enchaînement, pas la structure du vrai jeu."""
    import asyncio
    from bogam import construction as c

    c.journal.clear()
    c.enregistrer_catalogue([{**CATALOGUE_TEST[0], "batiments": [
        {"id": "2", "nom": "Mine de cristal", "page": "supplies", "niveau": 39},
        {"id": "14", "nom": "Usine de robots", "page": "facilities", "niveau": 11},
    ]}])
    c.enregistrer_objectifs(True, {"niveau-111-2": "40", "niveau-111-14": "12"})
    clics, visitees = [], []
    etat = {"clique": False}

    class Bouton:
        def __init__(self, sel): self.sel = sel
        async def count(self): return 1
        async def click(self, timeout=0): clics.append(self.sel); etat["clique"] = True

    class Page:
        url = ""

        async def goto(self, url, **_): visitees.append(url); self.url = url
        async def wait_for_load_state(self, *_, **__): pass
        def locator(self, sel): return Bouton(sel)
        async def wait_for_timeout(self, _): pass
        async def close(self): pass

    async def faux_lire_page(page):
        occupee = etat["clique"] and ("supplies" in visitees[-1] or "facilities" in visitees[-1])  # file partagée
        bats = [_bat("14", "Usine de robots", 11)] if "facilities" in visitees[-1] else [_bat("2", "Mine de cristal", 39)]
        return {"batiments": bats, "files": {"batiments": "occupee" if occupee else "libre", "vie": "inconnue"}}

    class Contexte:
        async def new_page(self): return Page()

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(c, "lire_page", faux_lire_page)
    monkeypatch.setattr(c.humain, "pause", sans_pause)
    lancees = asyncio.run(c.passage(Contexte(), "s1-fr.ogame.gameforge.com"))
    assert lancees == 1
    assert clics == ["li.technology[data-technology='2'] button.upgrade"]  # la mine de cristal, rien d'autre
    # (la file Ressources+Installations est partagée : après ce clic, les Installations ne sont plus touchées)
    assert any("construction lancée" in ligne for ligne in c.journal)
    assert any("component=facilities" in u for u in visitees)  # les Installations sont regardées aussi
    assert "cp=" not in visitees[0]  # échauffement : d'abord une page du jeu sans planète choisie


def test_passage_sans_interrupteur_ne_fait_rien(client):
    import asyncio
    from bogam import construction as c

    c.enregistrer_catalogue(CATALOGUE_TEST)
    c.enregistrer_objectifs(False, {"niveau-111-1": "50"})

    class Contexte:
        async def new_page(self): raise AssertionError("aucune page ne doit être ouverte")

    assert asyncio.run(c.passage(Contexte(), "h")) == 0


CATALOGUE_DEUX = [
    CATALOGUE_TEST[0],
    {"cp": "333", "nom": "Colonie", "coord": "[2:179:15]", "batiments": [
        {"id": "4", "nom": "Centrale électrique solaire", "page": "supplies", "niveau": 0},
    ]},
]


def test_matrice_toutes_les_planetes_en_colonnes_et_batiments_en_lignes(client):
    from bogam import construction

    cat = {"planetes": [
        {"cp": "111", "nom": "G3-399", "coord": "[3:399:15]", "batiments": [
            {"id": "1", "nom": "Mine de métal", "page": "supplies", "niveau": 47},
            {"id": "13106", "nom": "Centre d'assemblage", "page": "lfbuildings", "niveau": 5}]},
        {"cp": "333", "nom": "Colonie", "coord": "[2:179:15]", "batiments": [
            {"id": "1", "nom": "Mine de métal", "page": "supplies", "niveau": 30},
            {"id": "4", "nom": "Centrale solaire", "page": "supplies", "niveau": 0},
            {"id": "13201", "nom": "Autre forme de vie", "page": "lfbuildings", "niveau": 2}]},
    ]}
    m = construction.matrice(cat, {"111": {"1": 50}, "333": {"1": 25}})
    assert [p["cp"] for p in m["planetes"]] == ["111", "333"]
    ressources = next(g for g in m["groupes"] if g["page"] == "supplies")
    assert [l["id"] for l in ressources["lignes"]] == ["1", "4"]  # lignes = union des bâtiments, ordre de lecture
    mine, solaire = ressources["lignes"]
    assert [c["niveau"] for c in mine["cellules"]] == [47, 30]
    assert [c["objectif"] for c in mine["cellules"]] == [50, 25]
    assert solaire["cellules"][0] is None and solaire["cellules"][1]["niveau"] == 0  # la planète 111 n'a pas ce bâtiment
    vie = next(g for g in m["groupes"] if g["page"] == "lfbuildings")
    assert [l["id"] for l in vie["lignes"]] == ["13106", "13201"]  # formes de vie différentes : chacune sa ligne
    assert vie["lignes"][0]["cellules"][1] is None and vie["lignes"][1]["cellules"][0] is None
    # une saisie refusée reste affichée à la place de l'objectif enregistré
    m2 = construction.matrice(cat, {"111": {"1": 50}}, {"niveau-111-1": "abc"})
    assert m2["groupes"][0]["lignes"][0]["cellules"][0]["objectif"] == "abc"


def test_page_toutes_les_planetes_visibles_avec_objectif_en_evidence(client):
    c, _, _ = client
    from bogam import construction

    construction.enregistrer_catalogue(CATALOGUE_DEUX)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    page = c.get("/reglages?section=constructions").text
    assert 'name="niveau-111-1"' in page and 'name="niveau-333-4"' in page  # les deux planètes, une seule page
    assert "G3-399" in page and "Colonie" in page
    assert '<span class="cible">47 → 50</span>' in page  # niveau actuel → objectif
    assert 'name="niveau-333-4" value=""' in page and "plus-ligne" in page  # pas d'objectif ; +1 par ligne
    assert 'class="cellule vide"' in page  # la colonie n'a pas la mine de métal... et G3-399 pas la centrale
    assert 'name="planete"' not in page


def test_enregistrer_remplace_tout_et_garde_la_saisie_refusee(client):
    c, _, _ = client
    from bogam import construction

    construction.enregistrer_catalogue(CATALOGUE_DEUX)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50", "niveau-333-4": "2"})
    r = c.post("/reglages/constructions", data={"actif": "1", "niveau-111-1": "51", "niveau-333-4": ""}, follow_redirects=False)
    assert r.headers["location"] == "/reglages?section=constructions&ok=enregistre"
    assert construction.objectifs()["planetes"] == {"111": {"1": 51}}  # la case vidée n'a plus d'objectif
    refus = c.post("/reglages/constructions", data={"niveau-111-1": "x", "niveau-333-4": "3"})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text and 'value="x"' in refus.text
    assert construction.objectifs()["planetes"] == {"111": {"1": 51}}


# --- Session de jeu perdue : détection et relance automatique (GRAZI-75) --------------------


def _ecran_factice(reponse):
    """Un Ecran dont `requete` renvoie `reponse` (tuple) ou lève l'exception donnée."""
    from bogam.ecran import Ecran

    e = Ecran()

    async def requete(methode, adresse, entetes, corps):
        if isinstance(reponse, Exception):
            raise reponse
        return reponse

    e.requete = requete
    return e


@pytest.mark.parametrize("reponse,attendu", [
    ((302, {"location": "https://lobby.ogame.gameforge.com?language=fr"}, b""), True),  # OBSERVÉ : session perdue
    ((200, {}, b"<html>"), False),
    ((302, {"location": "/game/index.php?page=ingame&component=overview"}, b""), False),  # redirection interne
    ((302, {"location": "https://s288-fr.ogame.gameforge.com/game/x"}, b""), False),  # reste sur le serveur de jeu
    ((502, {}, b""), None),  # erreur du serveur : on ne conclut pas
    (OSError("réseau"), None),
])
def test_session_jeu_perdue_detection(client, reponse, attendu):
    import asyncio

    assert asyncio.run(_ecran_factice(reponse).session_jeu_perdue("s288-fr.ogame.gameforge.com")) is attendu


def _preparer_relance(client, monkeypatch, serveur="Galileo"):
    import asyncio
    from bogam import construction, reglages

    reglages.enregistrer("compte", {"alias": "P", "serveur": serveur})
    construction.journal.clear()
    appels = []

    class Page:
        def is_closed(self): return False
        async def goto(self, url, **_): appels.append(url)

    e = _ecran_factice((200, {}, b""))
    e._page = Page()
    e.hote_jeu = "s288-fr.ogame.gameforge.com"

    async def faux_lancement(contexte): appels.append("lancement")

    monkeypatch.setattr(e, "_boucle_lancement", faux_lancement)
    return asyncio, e, appels


def test_relancer_retourne_au_lobby_puis_relance_le_serveur(client, monkeypatch):
    from bogam import construction

    asyncio, e, appels = _preparer_relance(client, monkeypatch)
    assert asyncio.run(e.relancer(object())) is True
    assert appels == ["https://lobby.ogame.gameforge.com/fr_FR/", "lancement"]
    assert e.hote_jeu is None and "relance automatique n°1" in e.lancement_etat
    assert any("relance automatique n°1" in ligne for ligne in construction.journal)


def test_relancer_s_arrete_apres_trois_relances_en_une_heure(client, monkeypatch):
    asyncio, e, appels = _preparer_relance(client, monkeypatch)
    for _ in range(3):
        assert asyncio.run(e.relancer(object())) is True
    e.hote_jeu = "s288-fr.ogame.gameforge.com"
    appels.clear()
    assert asyncio.run(e.relancer(object())) is False  # 4e : refusée
    assert appels == [] and e.hote_jeu is None  # rien n'est fait, la surveillance s'arrête
    assert "déjà relancée 3 fois" in e.lancement_etat


def test_session_perdue_pendant_la_lecture_ou_le_passage(client):
    import asyncio
    from bogam import construction as c

    c.enregistrer_catalogue(CATALOGUE_TEST)
    c.enregistrer_objectifs(True, {"niveau-111-1": "50"})

    class Page:
        url = "https://lobby.ogame.gameforge.com/fr_FR/?language=fr"  # le jeu a renvoyé vers le lobby

        async def goto(self, url, **_): pass
        async def close(self): pass

    class Contexte:
        async def new_page(self): return Page()

    with pytest.raises(c.SessionPerdue):
        asyncio.run(c.passage(Contexte(), "s288-fr.ogame.gameforge.com"))
    with pytest.raises(c.SessionPerdue):
        asyncio.run(c.lire_tout(Contexte(), "s288-fr.ogame.gameforge.com"))


def test_surveillance_relance_apres_deux_constats_et_pas_sans_serveur(client, monkeypatch):
    import asyncio
    from bogam import ecran as module, reglages

    monkeypatch.setattr(module.fonctionnalites, "delai", lambda _id: 0.01)
    monkeypatch.setattr(module, "CONFIRMATION", 0.01)

    async def scenario(serveur, verdicts):
        reglages.enregistrer("compte", {"alias": "P", "serveur": serveur})
        e = _ecran_factice((200, {}, b""))
        contexte = object()
        e._contexte = contexte
        e.hote_jeu = "s288-fr.ogame.gameforge.com"
        vus, relances = list(verdicts), []

        async def perdue(hote): return vus.pop(0) if vus else False

        async def relancer(ctx): relances.append(ctx); e._contexte = None  # arrête la boucle

        e.session_jeu_perdue, e.relancer = perdue, relancer
        tache = asyncio.ensure_future(e._boucle_surveillance(contexte))
        await asyncio.sleep(0.3)
        e._contexte = None
        await tache
        return relances

    assert len(asyncio.run(scenario("Galileo", [True, True]))) == 1  # perdue deux fois de suite : relance
    assert asyncio.run(scenario("Galileo", [True, False])) == []  # un faux positif ne relance pas
    assert asyncio.run(scenario("Galileo", [None, None, None])) == []  # on ne sait pas : pas de relance
    assert asyncio.run(scenario("", [True, True])) == []  # sans « Serveur à lancer », aucune relance


def test_lecture_reessaie_quand_la_page_change_pendant_la_lecture(client):
    """OBSERVÉ sur le vrai jeu : « Execution context was destroyed » juste après un lancement."""
    import asyncio
    from bogam import construction as c

    class Page:
        def __init__(self, pannes, erreur="Page.evaluate: Execution context was destroyed, most likely because of a navigation"):
            self.pannes, self.erreur, self.appels, self.attentes = pannes, erreur, 0, 0

        async def evaluate(self, script, argument=None):
            self.appels += 1
            if self.pannes:
                self.pannes -= 1
                raise RuntimeError(self.erreur)
            return {"batiments": [{"id": "1", "nom": "Mine", "niveau": 3, "statut": "on", "bouton": True}], "files": {"batiments": "libre"}}

        async def wait_for_load_state(self, *_, **__): self.attentes += 1
        async def wait_for_timeout(self, _): pass

    page = Page(pannes=2)
    assert (asyncio.run(c.lire_page(page)))["batiments"][0]["niveau"] == 3
    assert page.appels == 3 and page.attentes == 2  # deux pannes, attente du chargement, puis réussite
    with pytest.raises(RuntimeError):  # une panne qui dure : l'erreur remonte (et sera écrite au journal)
        asyncio.run(c.lire_page(Page(pannes=99)))
    page = Page(pannes=1, erreur="autre erreur")
    with pytest.raises(RuntimeError):  # une autre erreur n'est pas réessayée
        asyncio.run(c.lire_page(page))
    assert page.appels == 1


def test_passage_ecrit_pourquoi_il_ne_construit_rien_sans_se_repeter(client, monkeypatch):
    import asyncio
    from bogam import construction as c

    c.journal.clear()
    c._derniere_decision.clear()
    c.enregistrer_catalogue([{**CATALOGUE_TEST[0], "batiments": [{"id": "2", "nom": "Mine de cristal", "page": "supplies", "niveau": 39}]}])
    c.enregistrer_objectifs(True, {"niveau-111-2": "40"})

    class Page:
        url = ""
        async def goto(self, url, **_): self.url = url
        def locator(self, sel): raise AssertionError("aucun clic attendu")
        async def close(self): pass

    class Contexte:
        async def new_page(self): return Page()

    async def occupee(page):
        return {"batiments": [_bat("2", "Mine de cristal", 39)], "files": {"batiments": "occupee", "vie": "inconnue"}}

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(c, "lire_page", occupee)
    monkeypatch.setattr(c.humain, "pause", sans_pause)
    for _ in range(3):
        asyncio.run(c.passage(Contexte(), "s1-fr.ogame.gameforge.com"))
    lignes = [l for l in c.journal if "rien à construire" in l]
    assert len(lignes) == 1 and "déjà en cours" in lignes[0]  # trois passages identiques : une seule ligne


def test_passage_reconnait_une_construction_instantanee(client, monkeypatch):
    """OBSERVÉ : une amélioration de bas niveau dure ~1 s ; après le clic la file est déjà libre mais le niveau a monté."""
    import asyncio
    from bogam import construction as c

    c.journal.clear()
    c._derniere_decision.clear()
    c.enregistrer_catalogue([{**CATALOGUE_TEST[0], "batiments": [{"id": "4", "nom": "Centrale électrique solaire", "page": "supplies", "niveau": 2}]}])
    c.enregistrer_objectifs(True, {"niveau-111-4": "3"})
    etat = {"clique": False}

    class Bouton:
        async def count(self): return 1
        async def click(self, timeout=0): etat["clique"] = True

    class Page:
        url = ""
        async def goto(self, url, **_): self.url = url
        async def wait_for_load_state(self, *_, **__): pass
        def locator(self, sel): return Bouton()
        async def wait_for_timeout(self, _): pass
        async def close(self): pass

    class Contexte:
        async def new_page(self): return Page()

    async def lire(page):
        return {"batiments": [_bat("4", "Centrale électrique solaire", 3 if etat["clique"] else 2)], "files": {"batiments": "libre", "vie": "inconnue"}}

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(c, "lire_page", lire)
    monkeypatch.setattr(c.humain, "pause", sans_pause)
    assert asyncio.run(c.passage(Contexte(), "s1-fr.ogame.gameforge.com")) == 1
    assert any("construction lancée (terminée, niveau 3)" in l for l in c.journal)


def test_passage_relit_une_seconde_fois_quand_le_jeu_actualise_en_retard(client, monkeypatch):
    """OBSERVÉ : juste après le clic, la première relecture montre encore l'ancien niveau ; la seconde, le bon."""
    import asyncio
    from bogam import construction as c

    c.journal.clear()
    c._derniere_decision.clear()
    c.enregistrer_catalogue([{**CATALOGUE_TEST[0], "batiments": [{"id": "4", "nom": "Centrale électrique solaire", "page": "supplies", "niveau": 3}]}])
    c.enregistrer_objectifs(True, {"niveau-111-4": "4"})
    etat = {"clique": False, "rechargements": 0}

    class Bouton:
        async def count(self): return 1
        async def click(self, timeout=0): etat["clique"] = True

    class Page:
        url = ""
        async def goto(self, url, **_):
            self.url = url
            if etat["clique"]:
                etat["rechargements"] += 1
        async def wait_for_load_state(self, *_, **__): pass
        def locator(self, sel): return Bouton()
        async def wait_for_timeout(self, _): pass
        async def close(self): pass

    class Contexte:
        async def new_page(self): return Page()

    async def lire(page):
        en_retard = etat["clique"] and etat["rechargements"] < 2  # 1re relecture : ancien niveau
        niveau = 4 if etat["clique"] and not en_retard else 3
        return {"batiments": [_bat("4", "Centrale électrique solaire", niveau)], "files": {"batiments": "libre", "vie": "inconnue"}}

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(c, "lire_page", lire)
    monkeypatch.setattr(c.humain, "pause", sans_pause)
    assert asyncio.run(c.passage(Contexte(), "s1-fr.ogame.gameforge.com")) == 1
    assert etat["rechargements"] == 2
    assert any("construction lancée (terminée, niveau 4)" in l for l in c.journal)


def test_verification_tolerante_quand_le_jeu_navigue_apres_le_clic(client, monkeypatch):
    """OBSERVÉ (29/11/2026) : « Page.reload: net::ERR_ABORTED » juste après le clic. La construction avait réussi."""
    import asyncio
    from bogam import construction as c

    c.journal.clear()
    c._derniere_decision.clear()
    c.enregistrer_catalogue([{**CATALOGUE_TEST[0], "batiments": [{"id": "4", "nom": "Centrale électrique solaire", "page": "supplies", "niveau": 4}]}])
    c.enregistrer_objectifs(True, {"niveau-111-4": "5"})
    etat = {"clique": False, "echecs": 1}

    class Bouton:
        async def count(self): return 1
        async def click(self, timeout=0): etat["clique"] = True

    class Page:
        url = ""

        async def goto(self, url, **_):
            self.url = url
            if etat["clique"] and etat["echecs"] > 0:
                etat["echecs"] -= 1
                raise RuntimeError("Page.goto: net::ERR_ABORTED; maybe frame was detached?")

        async def wait_for_load_state(self, *_, **__): pass
        async def wait_for_timeout(self, _): pass
        def locator(self, sel): return Bouton()
        async def close(self): pass

    class Contexte:
        async def new_page(self): return Page()

    async def lire(page):
        return {"batiments": [_bat("4", "Centrale électrique solaire", 5 if etat["clique"] else 4)], "files": {"batiments": "libre", "vie": "inconnue"}}

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(c, "lire_page", lire)
    monkeypatch.setattr(c.humain, "pause", sans_pause)
    # un premier rechargement échoue, le deuxième réussit : la construction est bien constatée
    assert asyncio.run(c.passage(Contexte(), "s1-fr.ogame.gameforge.com")) == 1
    assert any("construction lancée (terminée, niveau 5)" in l for l in c.journal)

    # si le rechargement échoue toujours : pas d'exception, le passage continue et le journal le dit
    c.journal.clear()
    etat.update(clique=False, echecs=99)
    assert asyncio.run(c.passage(Contexte(), "s1-fr.ogame.gameforge.com")) == 0
    assert any("la vérification a échoué" in l and "à vérifier dans le jeu" in l for l in c.journal)



# --- Fonctionnalités : interrupteur + délai aléatoire dans le menu de chacune (GRAZI-76) ---------


def _carte(**changements):
    """Saisie de la carte d'une fonctionnalité à délai : « Relancer toutes les 0 h 25 min à 1 h 0 min », allumée."""
    saisie = {"actif": "1", "h_min": "0", "m_min": "25", "h_max": "1", "m_max": "0"}
    saisie.update(changements)
    return {k: v for k, v in saisie.items() if v is not None}


def test_fonctionnalites_valeurs_par_defaut_gardent_le_comportement_d_avant(client):
    from bogam import fonctionnalites as f

    assert f.etat("lancement") == {"actif": True, "delai_min": 3, "delai_max": 3}
    assert f.etat("surveillance") == {"actif": True, "delai_min": 60, "delai_max": 60}
    assert f.etat("constructions") == {"actif": False, "delai_min": 300, "delai_max": 300}


def test_chaque_fonctionnalite_a_sa_page_avec_sa_carte(client):
    c, _, _ = client
    menu = c.get("/reglages").text
    for section, titre in (("lancement", "Lancement du serveur"), ("surveillance", "Surveillance de la session"), ("constructions", "Constructions")):
        assert f'href="/reglages?section={section}"' in menu and titre in menu
        page = c.get(f"/reglages?section={section}").text
        assert 'name="actif"' in page and f'action="/reglages/fonctionnalites/{section}"' in page and "Enregistrer" in page
    assert "Fonctionnalités" not in menu  # plus de page commune : tout se règle dans le menu de chaque fonctionnalité
    # Délai « Relancer toutes les … à … » : seulement pour la surveillance et les constructions
    assert "Relancer toutes les" in c.get("/reglages?section=constructions").text
    assert 'name="h_min" type="number" inputmode="numeric" min="0" max="24" step="1" required value="0"' in c.get("/reglages?section=surveillance").text
    assert 'name="m_min"' not in c.get("/reglages?section=lancement").text
    assert "Prochain passage : aucun (éteinte)" in c.get("/reglages?section=constructions").text


def test_carte_enregistre_interrupteur_et_delai(client):
    from bogam import construction, fonctionnalites as f

    c, _, _ = client
    r = c.post("/reglages/fonctionnalites/constructions", data=_carte(), follow_redirects=False)
    assert r.status_code == 303 and r.headers["location"] == "/reglages?section=constructions&ok=enregistre"
    assert f.etat("constructions") == {"actif": True, "delai_min": 25 * 60, "delai_max": 3600}
    assert construction.objectifs()["actif"] is True  # l'interrupteur des constructions est enregistré avec elles
    page = c.get("/reglages?section=constructions").text
    assert 'name="m_min" type="number" inputmode="numeric" min="0" max="59" step="1" required value="25"' in page and "checked" in page
    c.post("/reglages/fonctionnalites/surveillance", data=_carte(actif=None, h_min="0", m_min="2", h_max="0", m_max="2"))
    assert f.etat("surveillance") == {"actif": False, "delai_min": 120, "delai_max": 120}  # case décochée
    assert f.etat("constructions")["actif"] is True  # une carte ne touche pas les autres


def test_carte_du_lancement_ne_change_que_l_interrupteur(client):
    from bogam import fonctionnalites as f

    c, _, _ = client
    c.post("/reglages/fonctionnalites/lancement", data={})  # case décochée
    assert f.etat("lancement") == {"actif": False, "delai_min": 3, "delai_max": 3}
    c.post("/reglages/fonctionnalites/lancement", data={"actif": "1"})
    assert f.etat("lancement") == {"actif": True, "delai_min": 3, "delai_max": 3}


def test_enregistrer_le_tableau_des_constructions_ne_change_pas_l_interrupteur(client):
    from bogam import construction

    c, _, _ = client
    construction.enregistrer_catalogue(CATALOGUE_TEST)
    c.post("/reglages/fonctionnalites/constructions", data=_carte())  # allumées
    c.post("/reglages/constructions", data={"niveau-111-1": "50"})  # le tableau n'a plus d'interrupteur
    assert construction.objectifs() == {"actif": True, "planetes": {"111": {"1": 50}}}
    c.post("/reglages/fonctionnalites/constructions", data=_carte(actif=None))  # éteintes : les objectifs restent
    assert construction.objectifs() == {"actif": False, "planetes": {"111": {"1": 50}}}


@pytest.mark.parametrize("changements,morceau", [
    ({"h_min": "abc"}, "Le délai minimum doit être en heures"),
    ({"m_max": ""}, "Le délai maximum doit être en heures"),
    ({"m_min": "60"}, "minutes (0 à 59)"),
    ({"h_min": "-1"}, "Le délai minimum doit être en heures"),
    ({"h_min": "0", "m_min": "0"}, "de 1 minute à 24 heures"),
    ({"h_max": "24", "m_max": "1"}, "de 1 minute à 24 heures"),
    ({"h_min": "2", "h_max": "1"}, "ne peut pas dépasser"),
])
def test_carte_saisie_refusee_n_ecrit_rien_et_reste_affichee(client, changements, morceau):
    from bogam import fonctionnalites as f

    c, _, dossier = client
    avant = f.etat("surveillance")
    r = c.post("/reglages/fonctionnalites/surveillance", data=_carte(**changements))
    assert r.status_code == 400 and morceau in r.text and "Rien n'a été enregistré" in r.text
    assert f'value="{changements.get("h_min", "0")}"' in r.text  # ce qui a été tapé reste à l'écran
    assert f.etat("surveillance") == avant and not (dossier / "reglages" / "fonctionnalites.json").exists()


def test_carte_fonctionnalite_inconnue(client):
    c, _, _ = client
    assert c.post("/reglages/fonctionnalites/defaut", data={}).status_code == 404
    assert c.post("/reglages/fonctionnalites/nimporte", data={}).status_code == 404


def test_fonctionnalites_fichier_abime_et_delai_aleatoire(client):
    from bogam import fonctionnalites as f, reglages

    c, _, _ = client
    reglages._ecrire_fichier("fonctionnalites.json", {
        "lancement": {"actif": "oui", "delai_min": 9, "delai_max": 2},
        "surveillance": {"actif": False, "delai_min": True, "delai_max": "x"},
        "constructions": "n'importe quoi",
    })
    assert f.etat("lancement") == {"actif": True, "delai_min": 3, "delai_max": 3}
    assert f.etat("surveillance") == {"actif": False, "delai_min": 60, "delai_max": 60}
    c.post("/reglages/fonctionnalites/surveillance", data=_carte(m_min="10", h_max="0", m_max="20"))
    tirages = {f.delai("surveillance") for _ in range(50)}
    assert all(600 <= t <= 1200 for t in tirages) and len(tirages) > 1  # bornes respectées, pas toujours la même valeur
    assert {f.delai("lancement") for _ in range(10)} == {3.0}  # min = max : délai fixe


def test_suivi_prochain_et_dernier_passage(client):
    from bogam import fonctionnalites as f

    f.reinitialiser_suivi()
    f.enregistrer("surveillance", _carte())
    assert f.texte_suivi("surveillance", 1000) == "Prochain passage : dès que le jeu est ouvert · Dernier passage : aucun depuis le démarrage"
    f.planifier("surveillance", 0)
    f.noter_passage("surveillance", "session valide")
    import time
    maintenant = time.time()
    assert f.texte_suivi("surveillance", maintenant + 1) == "Prochain passage : maintenant · Dernier passage : il y a 1 min — session valide"
    f.planifier("surveillance", 25 * 60)
    texte = f.texte_suivi("surveillance", maintenant + 8 * 3600)
    assert "Dernier passage : il y a 8 h — session valide" in texte
    f.planifier("surveillance", 90 * 60)
    assert "Prochain passage : dans 1 h 30" in f.texte_suivi("surveillance")
    f.enregistrer("surveillance", _carte(actif=None))
    assert f.texte_suivi("surveillance").startswith("Prochain passage : aucun (éteinte)")
    f.reinitialiser_suivi()


def test_lancement_eteint_ne_clique_rien_et_le_dit(monkeypatch, tmp_path):
    from bogam import fonctionnalites

    clics = []
    e = _ecran_pour_lancement(monkeypatch, tmp_path, "Andromeda", clics)
    fonctionnalites.enregistrer("lancement", {})
    asyncio.run(e._boucle_lancement(e._contexte))
    assert clics == [] and "Lancement automatique éteint" in e.lancement_etat


@pytest.mark.parametrize("lancement,attendu", [("1", 1), (None, 0)])
def test_redemarrage_respecte_l_interrupteur_du_lancement(monkeypatch, tmp_path, lancement, attendu):
    from bogam import fonctionnalites

    e, ouvertures = _ecran_redemarrage(monkeypatch, tmp_path, "Galileo", True)
    fonctionnalites.enregistrer("lancement", {"actif": lancement} if lancement else {})
    asyncio.run(e.demarrer_apres_redemarrage())
    assert len(ouvertures) == attendu


@pytest.mark.parametrize("fonction,eteinte,relances", [
    (None, None, 1),
    ("surveillance", True, 0),  # surveillance éteinte : pas de relance
    ("lancement", True, 0),  # la relance passe par le lancement : éteint, pas de relance
])
def test_surveillance_respecte_les_interrupteurs(client, monkeypatch, fonction, eteinte, relances):
    from bogam import ecran as module, fonctionnalites, reglages

    monkeypatch.setattr(module.fonctionnalites, "delai", lambda _id: 0.01)
    monkeypatch.setattr(module, "CONFIRMATION", 0.01)
    reglages.enregistrer("compte", {"alias": "P", "serveur": "Galileo"})
    fonctionnalites.reinitialiser_suivi()
    if eteinte:
        fonctionnalites.enregistrer(fonction, {} if fonction == "lancement" else _carte(actif=None))

    async def scenario():
        e = _ecran_factice((200, {}, b""))
        contexte = object()
        e._contexte, e.hote_jeu, faits = contexte, "s288-fr.ogame.gameforge.com", []

        async def perdue(hote): return True

        async def relancer(ctx): faits.append(ctx); e._contexte = None

        e.session_jeu_perdue, e.relancer = perdue, relancer
        tache = asyncio.ensure_future(e._boucle_surveillance(contexte))
        await asyncio.sleep(0.3)
        e._contexte = None
        await tache
        return faits

    assert len(asyncio.run(scenario())) == relances
    if relances:  # le suivi garde ce qui s'est passé
        assert fonctionnalites._suivi["surveillance"]["resume"] == "session perdue : relance du serveur"


def test_surveillance_note_son_dernier_passage(client, monkeypatch):
    from bogam import ecran as module, fonctionnalites, reglages

    monkeypatch.setattr(module.fonctionnalites, "delai", lambda _id: 0.01)
    reglages.enregistrer("compte", {"alias": "P", "serveur": "Galileo"})
    fonctionnalites.reinitialiser_suivi()

    async def scenario(verdict):
        e = _ecran_factice((200, {}, b""))
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def perdue(hote): return verdict

        e.session_jeu_perdue = perdue
        tache = asyncio.ensure_future(e._boucle_surveillance(contexte))
        await asyncio.sleep(0.1)
        e._contexte = None
        await tache

    asyncio.run(scenario(False))
    assert fonctionnalites._suivi["surveillance"]["resume"] == "session valide"
    asyncio.run(scenario(None))
    assert "inconnu" in fonctionnalites._suivi["surveillance"]["resume"]
    fonctionnalites.reinitialiser_suivi()


def test_constructions_attendent_un_delai_aleatoire_entre_deux_passages(client, monkeypatch):
    """Premier passage tout de suite ; ensuite on attend le délai tiré ; après un échec, au plus RETOUR_APRES_ECHEC."""
    from bogam import construction, ecran as module, fonctionnalites

    c, _, _ = client
    construction.enregistrer_catalogue(CATALOGUE_TEST)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(module, "RETOUR_APRES_ECHEC", 0.05)
    tirages = []
    monkeypatch.setattr(fonctionnalites, "delai", lambda _id: tirages.append(1) or 100.0)  # un délai très long
    passages = []

    async def faux_passage(contexte, hote): passages.append(1); return 2

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.construction, "passage", faux_passage)

    async def scenario(echec):
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        if echec:
            async def casse(contexte, hote): passages.append(1); raise RuntimeError("panne")
            monkeypatch.setattr(module.construction, "passage", casse)
        tache = asyncio.ensure_future(e._boucle_constructions(contexte))
        await asyncio.sleep(0.4)
        e._contexte = None
        await tache

    asyncio.run(scenario(False))
    assert len(passages) == 1 and len(tirages) == 1  # un seul passage : le délai de 100 s n'est pas écoulé
    assert fonctionnalites._suivi["constructions"]["resume"] == "2 construction(s) lancée(s)"
    assert "Prochain passage : dans " in fonctionnalites.texte_suivi("constructions")
    passages.clear()
    asyncio.run(scenario(True))
    assert len(passages) > 1  # échec : nouvel essai après RETOUR_APRES_ECHEC (0,05 s), pas après 100 s
    assert "échec (RuntimeError)" in fonctionnalites._suivi["constructions"]["resume"]
    fonctionnalites.reinitialiser_suivi()


# --- Bouton On/Off et planning de la semaine (GRAZI-77) ----------------------------------------------


def _a(jour_mois_heure):
    """Un instant à l'heure de Paris : (jour de novembre 2026, heure, minute). Le 29 est un dimanche, le 30 un lundi."""
    from datetime import datetime, timedelta
    from zoneinfo import ZoneInfo

    j, h, m = jour_mois_heure  # 31 = mardi 1er décembre
    return datetime(2026, 11, 1, h, m, tzinfo=ZoneInfo("Europe/Paris")) + timedelta(days=j - 1)


def test_sans_reglage_le_bot_travaille_tout_le_temps(client):
    from bogam import planning

    assert planning.allume() and not planning.planning_suivi()
    assert planning.en_marche(_a((30, 3, 0))) and planning.en_marche(_a((29, 23, 59)))


def test_bouton_off_arrete_le_bot_et_garde_le_planning(client):
    from bogam import planning

    c, _, _ = client
    planning.enregistrer(True, {"lundi": [("08:00", "12:00")]})
    assert c.post("/bot", data={"etat": "off", "retour": "/reglages?section=planning"}, follow_redirects=False).headers["location"] == "/reglages?section=planning"
    assert not planning.allume() and not planning.en_marche(_a((30, 9, 0)))
    assert planning.jours()["lundi"] == [("08:00", "12:00")] and planning.planning_suivi()  # rien d'autre n'a bougé
    c.post("/bot", data={"etat": "on"})
    assert planning.en_marche(_a((30, 9, 0)))


def test_le_bouton_ne_renvoie_que_vers_une_page_du_site(client):
    c, _, _ = client
    for mauvais in ("https://autre.example/", "//autre.example/", "javascript:alert(1)"):
        assert c.post("/bot", data={"etat": "on", "retour": mauvais}, follow_redirects=False).headers["location"] == "/"


def test_le_bouton_est_dans_le_bandeau_de_chaque_page(client):
    c, _, _ = client
    for page in ("/", "/ecran", "/jeu", "/reglages"):
        html = c.get(page).text
        assert 'action="/bot"' in html and "BOT : ON" in html
    c.post("/bot", data={"etat": "off"})
    html = c.get("/").text
    assert "BOT : OFF" in html and 'name="etat" value="on"' in html


def test_planning_plages_par_jour(client):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("14:00", "18:30"), ("08:00", "12:00")], "mardi": [("22:00", "00:00")]}, (0, 0))
    assert planning.jours()["lundi"] == [("08:00", "12:00"), ("14:00", "18:30")]  # triées
    assert planning.jours()["mardi"] == [("22:00", "24:00")]  # fin à minuit
    lundi = lambda h, m: _a((30, h, m))
    assert not planning.en_marche(lundi(7, 59)) and planning.en_marche(lundi(8, 0))
    assert planning.en_marche(lundi(11, 59)) and not planning.en_marche(lundi(12, 0))
    assert not planning.en_marche(lundi(13, 0)) and planning.en_marche(lundi(18, 29)) and not planning.en_marche(lundi(18, 30))
    assert not planning.en_marche(_a((29, 12, 0)))  # dimanche : aucune plage = inactif toute la journée
    assert planning.en_marche(_a((31, 23, 59))) and not planning.en_marche(_a((31, 21, 59)))  # mardi : 22:00 → minuit


def test_planning_non_suivi_ignore_les_plages(client):
    from bogam import planning

    planning.enregistrer(False, {"lundi": [("08:00", "09:00")]})
    assert planning.en_marche(_a((30, 15, 0)))


def test_planning_refuse_les_plages_fausses_sans_rien_ecrire(client):
    from bogam import planning, reglages

    planning.enregistrer(True, {"lundi": [("08:00", "09:00")]}, (5, 20))
    for saisie in ({"lundi": [("12:00", "08:00")]}, {"lundi": [("08:00", "")]}, {"mardi": [("25:00", "26:00")]},
                   {"lundi": [("08:00", "10:00"), ("09:00", "11:00")]}, {"lundi": [("00:00", "00:00")]},
                   {"lundi": [(f"0{i}:00", f"0{i}:30") for i in range(9)]},
                   {"lundi": "08:00-10:00, bonjour"}, {"lundi": "8h-10h"}, {"lundi": "09:00-08:00"}):
        with pytest.raises(reglages.ErreurReglages):
            planning.enregistrer(True, saisie)
    for decalage in (("10", "5"), ("-1", "5"), ("a", "5"), ("1", "121"), ("", ""), ("1.5", "3")):
        with pytest.raises(reglages.ErreurReglages):
            planning.enregistrer(True, {"lundi": [("08:00", "09:00")]}, decalage)
    assert planning.jours()["lundi"] == [("08:00", "09:00")] and planning.decalage() == (5, 20)  # l'ancien planning est intact


def test_planning_champ_texte_accepte_plusieurs_plages(client):
    from bogam import planning

    planning.enregistrer(True, {"lundi": "14:00-18:30 ; 6:30–12:00", "mardi": "00:00-24:00", "jeudi": ""}, (0, 0))
    assert planning.jours()["lundi"] == [("06:30", "12:00"), ("14:00", "18:30")]
    assert planning.textes()["lundi"] == "06:30-12:00, 14:00-18:30" and planning.textes()["mardi"] == "00:00-24:00"
    assert planning.textes()["jeudi"] == ""


def test_page_planning_enregistre_et_affiche(client):
    from bogam import planning

    c, _, _ = client
    page = c.get("/reglages?section=planning").text
    assert "Planning de la semaine" in page and 'name="plages-dimanche"' in page and 'class="barre"' in page
    assert "Comment ça marche ?" in page and "Utiliser le planning" in page and 'name="decalage_min" type="number"' in page
    assert 'value="1"' in page and 'value="60"' in page  # décalage par défaut
    r = c.post("/reglages/planning", data={"suivre": "1", "plages-lundi": "08:00-12:00, 14:00-18:00", "plages-jeudi": "09:15-24:00",
                                           "decalage_min": "2", "decalage_max": "45"}, follow_redirects=False)
    assert r.status_code == 303 and r.headers["location"] == "/reglages?section=planning&ok=enregistre"
    assert planning.planning_suivi() and planning.decalage() == (2, 45)
    assert planning.jours()["lundi"] == [("08:00", "12:00"), ("14:00", "18:00")] and planning.jours()["jeudi"] == [("09:15", "24:00")]
    page = c.get("/reglages?section=planning").text
    assert 'value="08:00-12:00, 14:00-18:00"' in page and 'value="09:15-24:00"' in page and "checked" in page
    assert 'name="decalage_max" type="number" inputmode="numeric" min="0" max="120" step="1" required value="45"' in page


def test_page_planning_refus_garde_la_saisie(client):
    from bogam import planning

    c, _, _ = client
    r = c.post("/reglages/planning", data={"suivre": "1", "plages-lundi": "12:00-08:00", "decalage_min": "3", "decalage_max": "9"})
    assert r.status_code == 400 and "Rien n'a été enregistré" in r.text and 'value="12:00-08:00"' in r.text
    assert 'name="decalage_max" type="number" inputmode="numeric" min="0" max="120" step="1" required value="9"' in r.text
    assert not planning.planning_suivi() and planning.jours()["lundi"] == [] and planning.decalage() == (1, 60)
    r = c.post("/reglages/planning", data={"suivre": "1", "plages-lundi": "08:00-12:00", "decalage_min": "50", "decalage_max": "5"})
    assert r.status_code == 400 and "Décalage aléatoire" in r.text and planning.jours()["lundi"] == []


def test_planning_reprise_et_texte(client):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("08:00", "12:00")], "mercredi": [("10:00", "11:00")]}, (0, 0))
    s = planning.statut(_a((30, 13, 0)))  # lundi 13:00, hors plage
    assert not s["en_marche"] and "Reprise mercredi à 10:00" in s["texte"]
    assert "Reprise demain à 10:00" in planning.statut(_a((31, 9, 0)))["texte"]  # mardi 9:00 → mercredi
    assert "Reprise aujourd'hui à 08:00" in planning.statut(_a((30, 7, 0)))["texte"]
    assert planning.statut(_a((30, 9, 0)))["en_marche"]
    assert "Arrêt prévu aujourd'hui à 12:00" in planning.statut(_a((30, 9, 0)))["texte"]
    planning.enregistrer(True, {}, (0, 0))
    assert "Aucune plage" in planning.statut(_a((30, 9, 0)))["texte"]


def _tirages(monkeypatch, valeurs):
    """Les prochains tirages : des décalages signés en minutes, dans l'ordre (le signe dit avant / après)."""
    from bogam import planning

    suite = iter(valeurs)
    courant = {}

    def randint(a, b):
        courant["v"] = next(suite, a)  # au-delà de la liste (semaine suivante...) : le minimum
        assert a <= abs(courant["v"]) <= b  # le tirage reste entre les deux nombres saisis
        return abs(courant["v"])

    monkeypatch.setattr(planning.random, "randint", randint)
    monkeypatch.setattr(planning.random, "choice", lambda _: -1 if courant["v"] < 0 else 1)


def test_decalage_debut_et_fin_de_chaque_plage_tires_independamment(client, monkeypatch):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("08:00", "12:00")], "mardi": [("08:00", "12:00")]}, (1, 60))
    _tirages(monkeypatch, [-10, 25, 40, -5])  # début lundi, fin lundi, début mardi, fin mardi
    s = planning.statut(_a((30, 7, 0)))  # lundi 7 h : hors plage, le tirage du début est fait → réveil 7 h 50
    assert not s["en_marche"] and "Reprise aujourd'hui à 07:50" in s["texte"]
    assert not planning.en_marche(_a((30, 7, 49))) and planning.en_marche(_a((30, 7, 50)))
    assert "Arrêt prévu aujourd'hui à 12:25" in planning.statut(_a((30, 9, 0)))["texte"]  # fin 12:00 + 25
    assert planning.en_marche(_a((30, 12, 24))) and not planning.en_marche(_a((30, 12, 25)))
    s = planning.statut(_a((30, 13, 0)))  # le soir : le tirage du réveil de mardi est fait → 8 h 40
    assert "Reprise demain à 08:40" in s["texte"]
    assert not planning.en_marche(_a((31, 8, 39))) and planning.en_marche(_a((31, 8, 40)))
    assert "Arrêt prévu aujourd'hui à 11:55" in planning.statut(_a((31, 9, 0)))["texte"]  # fin 12:00 − 5


def test_un_tirage_fait_ne_change_plus_meme_apres_redemarrage(client, monkeypatch):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("08:00", "12:00")]}, (1, 60))
    _tirages(monkeypatch, [30])
    assert "Reprise aujourd'hui à 08:30" in planning.statut(_a((30, 7, 0)))["texte"]
    monkeypatch.setattr(planning.random, "randint", lambda a, b: pytest.fail("le tirage ne doit pas être refait"))
    for h, m in ((7, 1), (7, 30), (8, 0), (8, 29)):
        assert "Reprise aujourd'hui à 08:30" in planning.statut(_a((30, h, m)))["texte"]
    import json
    from bogam import reglages

    assert json.loads((reglages.dossier() / "planning_tirages.json").read_text()) == {"debut-2026-11-30T08:00": 30}  # gardé sur disque


def test_decalage_ne_fait_jamais_se_croiser_les_bords(client, monkeypatch):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("08:00", "08:30"), ("09:00", "09:30")]}, (0, 120))
    _tirages(monkeypatch, [120, -120, 120, -120])  # le maximum permis, dans le mauvais sens
    reels = []
    for minute in range(7 * 60, 10 * 60):
        reels.append(planning.en_marche(_a((30, minute // 60, minute % 60))))
    # chaque plage de 30 min garde au moins 1 minute, et les deux plages restent séparées
    assert any(reels) and reels.count(True) < 90
    transitions = sum(1 for a, b in zip(reels, reels[1:]) if a != b)
    assert transitions == 4  # allumé / éteint / allumé / éteint : pas de recouvrement


def test_minuit_ne_coupe_pas_le_bot_et_un_tirage_ne_touche_pas_a_minuit(client, monkeypatch):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("20:00", "24:00")], "mardi": [("00:00", "06:00")]}, (1, 60))
    _tirages(monkeypatch, [15, -20])  # début lundi 20:15, fin mardi 05:40 : rien pour minuit
    assert planning.en_marche(_a((30, 23, 59))) and planning.en_marche(_a((31, 0, 0))) and planning.en_marche(_a((31, 0, 1)))
    assert not planning.en_marche(_a((30, 20, 14))) and planning.en_marche(_a((30, 20, 15)))
    assert planning.en_marche(_a((31, 5, 39))) and not planning.en_marche(_a((31, 5, 40)))


def test_toute_la_semaine_sans_arret(client, monkeypatch):
    from bogam import planning

    planning.enregistrer(True, {j: "00:00-24:00" for j in planning.JOURS}, (1, 60))
    monkeypatch.setattr(planning.random, "randint", lambda a, b: pytest.fail("aucun bord : aucun tirage"))
    assert planning.en_marche(_a((30, 3, 0))) and planning.en_marche(_a((35, 23, 59)))
    assert "Arrêt prévu" not in planning.statut(_a((30, 3, 0)))["texte"]


def test_enregistrer_refait_les_tirages_a_venir_mais_pas_ceux_deja_passes(client, monkeypatch):
    from bogam import planning

    planning.enregistrer(True, {"lundi": [("08:00", "12:00")]}, (1, 60))
    _tirages(monkeypatch, [30, 10])
    assert planning.en_marche(_a((30, 9, 0)))  # lundi 9 h : début 8:30 et fin 12:10 tirés
    # on enregistre « maintenant » = lundi 9 h : le début (passé) est gardé, la fin (à venir) sera refaite
    monkeypatch.setattr(planning, "_maintenant", lambda: _a((30, 9, 0)))
    _tirages(monkeypatch, [-20])
    planning.enregistrer(True, {"lundi": [("08:00", "12:00")]}, (1, 60))
    assert "Arrêt prévu aujourd'hui à 11:40" in planning.statut(_a((30, 9, 0)))["texte"]
    assert planning.en_marche(_a((30, 8, 30)))  # le début déjà tiré (8:30) est resté : le bot n'a pas été mis en pause


def test_suivi_dit_que_la_fonctionnalite_est_en_pause(client):
    from bogam import fonctionnalites, planning

    planning.regler_allume(False)
    assert "en pause (bot éteint" in fonctionnalites.texte_suivi("surveillance")
    planning.regler_allume(True)
    assert "en pause" not in fonctionnalites.texte_suivi("surveillance")


def test_bot_eteint_les_constructions_ne_passent_pas_mais_la_lecture_oui(client, monkeypatch):
    from bogam import construction, ecran as module, planning

    construction.enregistrer_catalogue(CATALOGUE_TEST)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    passages, lectures = [], []

    async def faux_passage(contexte, hote): passages.append(1); return 0

    async def fausse_lecture(contexte, hote): lectures.append(1); return 1

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.construction, "passage", faux_passage)
    monkeypatch.setattr(module.construction, "lire_tout", fausse_lecture)
    planning.regler_allume(False)

    async def scenario(duree=0.2, lecture=False):
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu, e._lecture_demandee = contexte, "s288-fr.ogame.gameforge.com", lecture

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_constructions(contexte))
        await asyncio.sleep(duree)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteint : rien n'est construit
    asyncio.run(scenario(lecture=True))
    assert lectures == [1] and passages == []  # la lecture demandée à la main passe
    planning.regler_allume(True)
    asyncio.run(scenario())
    assert passages  # rallumé : les constructions reprennent


def test_bot_eteint_la_surveillance_ne_contacte_pas_le_jeu(client, monkeypatch):
    from bogam import ecran as module, fonctionnalites, planning, reglages

    monkeypatch.setattr(module.fonctionnalites, "delai", lambda _id: 0.01)
    reglages.enregistrer("compte", {"alias": "P", "serveur": "Galileo"})
    appels = []

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def perdue(hote): appels.append(1); return False

        e.session_jeu_perdue = perdue
        tache = asyncio.ensure_future(e._boucle_surveillance(contexte))
        await asyncio.sleep(0.1)
        e._contexte = None
        await tache

    planning.regler_allume(False)
    asyncio.run(scenario())
    assert appels == []
    planning.regler_allume(True)
    asyncio.run(scenario())
    assert appels
    fonctionnalites.reinitialiser_suivi()


def test_bot_eteint_le_lancement_ne_clique_pas_et_garde_le_temps(client, monkeypatch):
    from bogam import ecran as module, planning, reglages

    reglages.enregistrer("compte", {"alias": "P", "serveur": "Galileo"})
    monkeypatch.setattr(module.fonctionnalites, "delai", lambda _id: 0.01)
    monkeypatch.setattr(module, "DUREE_LANCEMENT", 0.05)  # sans la pause, le temps de recherche serait vite écoulé
    clics = []

    async def faux_lancer(page, nom): clics.append(nom); return True

    class Page:
        url = "https://lobby.ogame.gameforge.com/fr_FR/hub"
        def is_closed(self): return False

    monkeypatch.setattr(module.lancement, "lancer", faux_lancer)
    planning.regler_allume(False)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e._page = contexte, Page()
        tache = asyncio.ensure_future(e._boucle_lancement(contexte))
        await asyncio.sleep(0.3)
        pause = e.lancement_etat
        planning.regler_allume(True)
        await asyncio.sleep(0.1)
        e._contexte = None
        await tache
        return pause

    pause = asyncio.run(scenario())
    assert "en pause" in pause and "bot éteint" in pause
    assert clics  # après la reprise, le lancement a bien eu lieu (le temps de recherche n'avait pas été consommé)


# --- Expéditions automatiques (GRAZI-78) -------------------------------------------------------


def _etat_exp(exp=0, max_exp=8, flottes=1, max_flottes=26, **navires):
    return {"exp": exp, "maxExp": max_exp, "flottes": flottes, "maxFlottes": max_flottes, "vacances": False,
            "navires": {k: v for k, v in navires.items()}, "planete": {"galaxy": 3, "system": 399, "position": 15}}


def test_expeditions_combien_de_flottes_selon_slots_et_vaisseaux(client):
    from bogam import expeditions as x

    flotte = {"203": 5000, "219": 1}
    # 12 808 grands transporteurs mais un seul éclaireur : une seule flotte possible
    assert x.combien(_etat_exp(**{"203": 12808, "219": 1}), flotte)[0] == 1
    # vaisseaux en abondance : limité par les slots libres (8 - 3 = 5)
    assert x.combien(_etat_exp(exp=3, **{"203": 100000, "219": 50}), flotte)[0] == 5
    # limité par les slots de flotte (26 - 24 = 2)
    assert x.combien(_etat_exp(flottes=24, **{"203": 100000, "219": 50}), flotte)[0] == 2
    # limité par les vaisseaux (7 000 / 5 000 = 1)
    assert x.combien(_etat_exp(**{"203": 7000, "219": 9}), flotte)[0] == 1


def test_expeditions_rien_a_envoyer_et_pourquoi(client):
    from bogam import expeditions as x

    flotte = {"203": 5000}
    assert "tous les slots d'expédition sont pris (8/8)" in x.combien(_etat_exp(exp=8, **{"203": 9999}), flotte)[1]
    assert "slots de flotte" in x.combien(_etat_exp(flottes=26, **{"203": 9999}), flotte)[1]
    n, raison = x.combien(_etat_exp(**{"203": 4999}), flotte)
    assert n == 0 and "Grand transporteur" in raison and "4999" in raison
    assert x.combien(None, flotte)[0] == 0
    assert x.combien({"exp": None, "maxExp": 8, "flottes": 1, "maxFlottes": 26, "navires": {}}, flotte)[0] == 0  # page illisible
    assert x.combien({**_etat_exp(**{"203": 9999}), "vacances": True}, flotte)[0] == 0


def test_expeditions_reglages_enregistres_valides_et_relus(client):
    from bogam import construction as c, expeditions as x, reglages

    c.enregistrer_catalogue([{"cp": "1", "nom": "A", "coord": "[1:1:1]", "batiments": []}, {"cp": "2", "nom": "B", "coord": "[1:2:1]", "batiments": []}])
    x.enregistrer({"navire-203": " 5.000 ", "navire-219": "1", "navire-204": ""}, ["2", "1", "1"])
    assert x.reglage() == {"flotte": {"203": 5000, "219": 1}, "planetes": ["1", "2"], "max_par_planete": {}}  # ordre du catalogue, sans doublon
    for mauvais in ({"navire-203": "abc"}, {"navire-203": "0"}, {"navire-203": "-5"}, {"navire-203": "1e3"}, {"navire-203": "99999999999"}):
        with pytest.raises(reglages.ErreurReglages):
            x.enregistrer(mauvais, ["1"])
    with pytest.raises(reglages.ErreurReglages):
        x.enregistrer({"navire-203": "10"}, ["999"])  # planète jamais lue dans le jeu
    assert x.reglage() == {"flotte": {"203": 5000, "219": 1}, "planetes": ["1", "2"], "max_par_planete": {}}  # les refus n'ont rien écrit


def test_expeditions_valeurs_invalides_du_fichier_ignorees(client):
    from bogam import expeditions as x, reglages

    reglages._ecrire_fichier(x.FICHIER, {"flotte": {"203": "beaucoup", "219": True, "999": 5, "204": 3}, "planetes": ["12", "x", 7, None],
                                         "max_par_planete": {"12": 0, "7": 4, "99": 2}})
    assert x.reglage() == {"flotte": {"204": 3}, "planetes": ["12", "7"], "max_par_planete": {"7": 4}}


class _PageExp:
    """Une page de jeu factice : garde les adresses visitées."""
    def __init__(self): self.url, self.vues = "", []
    async def goto(self, url, **_): self.url = url; self.vues.append(url)
    async def close(self): pass


class _ContexteExp:
    def __init__(self): self.page = _PageExp()
    async def new_page(self): return self.page


def _preparer_passage(monkeypatch, etats, envoyer=None):
    """Prépare un passage : `etats` = liste des états lus successivement ; renvoie le journal des envois."""
    from bogam import construction as c, expeditions as x

    x.journal.clear(); x._derniere_decision.clear(); x.lever_suspension()
    c.enregistrer_catalogue([{"cp": "1", "nom": "Mère", "coord": "[3:399:15]", "batiments": []}])
    x.enregistrer({"navire-203": "5000", "navire-219": "1"}, ["1"])
    suite, envois = iter(etats), []

    async def lire(page): return next(suite)
    async def faux_envoi(page, flotte): envois.append(dict(flotte))
    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(x, "lire_etat", lire)
    monkeypatch.setattr(x, "envoyer", envoyer or faux_envoi)
    monkeypatch.setattr(x.humain, "pause", sans_pause)
    return envois


def test_expeditions_passage_remplit_les_slots_libres(client, monkeypatch):
    import asyncio
    from bogam import expeditions as x

    flotte_ok = {"203": 20000, "219": 3}
    envois = _preparer_passage(monkeypatch, [
        _etat_exp(exp=0, **flotte_ok),  # lecture avant le 1er envoi
        _etat_exp(exp=1, flottes=2, **flotte_ok),  # après le 1er envoi : le compteur a bougé, on envoie encore
        _etat_exp(exp=2, flottes=3, **{"203": 4000, "219": 1}),  # après le 2e envoi : plus assez de grands transporteurs
    ])
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 2
    assert envois == [{"203": 5000, "219": 1}] * 2
    assert x.etat_slots["expeditions"] == (2, 8)
    assert not x.suspension["raison"]
    assert any("expédition envoyée en position 16" in ligne for ligne in x.journal)


def test_expeditions_passage_respecte_le_maximum_par_planete(client, monkeypatch):
    import asyncio
    from bogam import expeditions as x

    flotte_ok = {"203": 99999, "219": 9}
    envois = _preparer_passage(monkeypatch, [
        _etat_exp(exp=0, **flotte_ok),
        _etat_exp(exp=1, flottes=2, **flotte_ok),  # 1 envoyée, le maximum réglé est 2 : on en envoie une 2e
        _etat_exp(exp=2, flottes=3, **flotte_ok),  # maximum atteint : plus d'envoi malgré les slots et les vaisseaux
    ])
    x.enregistrer({"navire-203": "5000", "navire-219": "1", "max-1": "2"}, ["1"])
    assert x.reglage()["max_par_planete"] == {"1": 2}
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 2
    assert len(envois) == 2 and not x.suspension["raison"]
    assert any("maximum de 2 expédition(s)" in ligne for ligne in x.journal)


def test_expeditions_maximum_par_planete_valide_et_affiche(client):
    from bogam import construction as c, expeditions as x

    cl, _, _ = client
    c.enregistrer_catalogue([{"cp": "1", "nom": "G3-399", "coord": "[3:399:15]", "batiments": []}])
    assert 'name="max-1"' in cl.get("/reglages?section=expeditions").text
    r = cl.post("/reglages/expeditions", data={"navire-203": "5000", "planete": ["1"], "max-1": "3"}, follow_redirects=False)
    assert r.status_code == 303 and x.reglage()["max_par_planete"] == {"1": 3}
    assert 'name="max-1" type="text" inputmode="numeric" autocomplete="off" value="3"' in cl.get("/reglages?section=expeditions").text
    for mauvais in ("0", "abc", "100", "-1"):
        refus = cl.post("/reglages/expeditions", data={"navire-203": "5000", "planete": ["1"], "max-1": mauvais})
        assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text
        assert x.reglage()["max_par_planete"] == {"1": 3}
    cl.post("/reglages/expeditions", data={"navire-203": "5000", "planete": ["1"], "max-1": ""}, follow_redirects=False)
    assert x.reglage()["max_par_planete"] == {}  # case vide : pas de limite


def test_expeditions_passage_s_arrete_quand_les_slots_sont_pleins(client, monkeypatch):
    import asyncio
    from bogam import expeditions as x

    envois = _preparer_passage(monkeypatch, [_etat_exp(exp=8, **{"203": 99999, "219": 9})])
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 0
    assert envois == []
    assert any("tous les slots d'expédition sont pris" in ligne for ligne in x.journal)


def test_expeditions_se_suspend_si_le_compteur_ne_bouge_pas(client, monkeypatch):
    """Une flotte envoyée ne se rattrape pas : si le compteur n'a pas bougé après un envoi, plus aucun envoi."""
    import asyncio
    from bogam import expeditions as x

    gros = {"203": 99999, "219": 9}
    envois = _preparer_passage(monkeypatch, [_etat_exp(exp=0, **gros), _etat_exp(exp=0, **gros)])
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 1
    assert len(envois) == 1 and "n'a pas augmenté" in x.suspension["raison"]
    assert x.a_lancer() is False  # rien ne repart tant que les réglages ne sont pas enregistrés de nouveau
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 0 and len(envois) == 1
    x.enregistrer({"navire-203": "5000"}, ["1"])
    assert x.suspension["raison"] == "" and x.a_lancer() is True


def test_expeditions_se_suspend_apres_une_erreur_pendant_l_envoi(client, monkeypatch):
    import asyncio
    from bogam import expeditions as x

    async def casse(page, flotte): raise RuntimeError("le navigateur a planté")

    _preparer_passage(monkeypatch, [_etat_exp(exp=0, **{"203": 99999, "219": 9})], envoyer=casse)
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 0
    assert "RuntimeError" in x.suspension["raison"]


def test_expeditions_une_verification_qui_echoue_n_envoie_rien_et_n_est_pas_une_suspension(client, monkeypatch):
    import asyncio
    from bogam import expeditions as x

    async def refuse(page, flotte): raise x.EnvoiRefuse("la mission Expédition n'est pas proposée")

    _preparer_passage(monkeypatch, [_etat_exp(exp=0, **{"203": 99999, "219": 9})], envoyer=refuse)
    assert asyncio.run(x.passage(_ContexteExp(), "s1-fr.ogame.gameforge.com")) == 0
    assert x.suspension["raison"] == "" and any("mission Expédition" in ligne for ligne in x.journal)


def test_expeditions_passage_session_perdue_remonte(client, monkeypatch):
    import asyncio
    from bogam import construction as c, expeditions as x

    _preparer_passage(monkeypatch, [_etat_exp(**{"203": 99999, "219": 9})])
    contexte = _ContexteExp()
    contexte.page.url = "https://lobby.ogame.gameforge.com/"

    async def goto_lobby(url, **_): contexte.page.url = "https://lobby.ogame.gameforge.com/"
    contexte.page.goto = goto_lobby
    with pytest.raises(c.SessionPerdue):
        asyncio.run(x.passage(contexte, "s1-fr.ogame.gameforge.com"))


def test_expeditions_page_et_enregistrement_par_la_page(client):
    from bogam import construction as c, expeditions as x

    cl, _, _ = client
    page = cl.get("/reglages?section=expeditions")
    assert page.status_code == 200 and "Expéditions" in page.text and "Aucune planète connue" in page.text
    c.enregistrer_catalogue([{"cp": "1", "nom": "G3-399", "coord": "[3:399:15]", "batiments": []}])
    page = cl.get("/reglages?section=expeditions").text
    assert 'name="planete" value="1"' in page and 'name="navire-203"' in page
    r = cl.post("/reglages/expeditions", data={"navire-203": "5000", "navire-219": "1", "planete": ["1"]}, follow_redirects=False)
    assert r.status_code == 303 and x.reglage() == {"flotte": {"203": 5000, "219": 1}, "planetes": ["1"], "max_par_planete": {}}
    refus = cl.post("/reglages/expeditions", data={"navire-203": "beaucoup", "planete": ["1"]})
    assert refus.status_code == 400 and "Grand transporteur" in refus.text and "Rien n'a été enregistré" in refus.text
    assert 'value="beaucoup"' in refus.text  # la saisie refusée reste affichée
    assert x.reglage()["flotte"] == {"203": 5000, "219": 1}


def test_expeditions_interrupteur_et_delai_comme_les_autres_fonctionnalites(client):
    from bogam import fonctionnalites as f

    cl, _, _ = client
    assert f.etat("expeditions") == {"actif": False, "delai_min": 600, "delai_max": 600}  # éteintes par défaut
    r = cl.post("/reglages/fonctionnalites/expeditions", data={"actif": "1", "h_min": "0", "m_min": "20", "h_max": "0", "m_max": "40"}, follow_redirects=False)
    assert r.status_code == 303
    assert f.etat("expeditions") == {"actif": True, "delai_min": 1200, "delai_max": 2400}
    assert "Expéditions" in cl.get("/reglages").text  # présent dans le menu


def test_expeditions_la_boucle_respecte_l_interrupteur_et_le_delai(client, monkeypatch):
    """Éteintes : aucun passage. Allumées : un passage tout de suite, puis on attend le délai tiré."""
    import asyncio
    from bogam import construction, expeditions, ecran as module, fonctionnalites

    cl, _, _ = client
    construction.enregistrer_catalogue([{"cp": "1", "nom": "A", "coord": "[3:399:15]", "batiments": []}])
    expeditions.enregistrer({"navire-203": "5000"}, ["1"])
    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(fonctionnalites, "delai", lambda _id: 100.0)
    passages = []

    async def faux_passage(contexte, hote): passages.append(hote); return 1

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.expeditions, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_expeditions(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteintes par défaut
    fonctionnalites.enregistrer("expeditions", {"actif": "1", "h_min": "0", "m_min": "10", "h_max": "0", "m_max": "10"})
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]  # un seul : le délai de 100 s n'est pas écoulé
    assert fonctionnalites._suivi["expeditions"]["resume"] == "1 expédition(s) envoyée(s)"
    fonctionnalites.reinitialiser_suivi()


# --- Recherche automatique (GRAZI-79) ----------------------------------------------------------


def _tech(ident, niveau, statut="on", bouton=True):
    from bogam import recherche as r

    return {"id": ident, "nom": r.NOM[ident], "niveau": niveau, "statut": statut, "bouton": bouton}


def test_recherche_choisit_dans_l_ordre_de_la_liste_sous_l_objectif(client):
    from bogam import recherche as r

    techs = [_tech("113", 20), _tech("120", 12), _tech("121", 11)]
    choix, raison, general = r.choisir(techs, {"120": 12, "121": 12, "113": 20}, "libre")
    assert choix["id"] == "121" and "11 → 12" in raison and not general  # 120 et 113 sont déjà à leur objectif
    choix, _, _ = r.choisir(techs, {"120": 15, "121": 15}, "libre")
    assert choix["id"] == "120"  # la première de la liste


def test_recherche_ne_lance_rien_si_la_file_est_occupee_meme_si_le_bouton_est_la(client):
    """OBSERVÉ : pendant une recherche, les autres gardent data-status="on" et leur bouton."""
    from bogam import recherche as r

    techs = [_tech("120", 12), _tech("121", 11, statut="active")]
    choix, raison, general = r.choisir(techs, {"120": 15}, "occupee")
    assert choix is None and "déjà en cours" in raison and general  # valable pour toutes les planètes
    assert r.choisir(techs, {"120": 15}, "inconnue")[0] is None


def test_recherche_rien_a_lancer_et_pourquoi(client):
    from bogam import recherche as r

    techs = [_tech("120", 12), _tech("121", 11, statut="off", bouton=False)]
    choix, raison, general = r.choisir(techs, {"121": 12}, "libre")
    assert choix is None and "pas assez de ressources" in raison and not general  # une autre planète peut l'autoriser
    choix, raison, general = r.choisir(techs, {"120": 12}, "libre")
    assert choix is None and raison == "objectifs atteints" and general
    assert r.choisir(techs, {}, "libre")[0] is None


def test_recherche_reglages_enregistres_valides_et_relus(client):
    import pytest
    from bogam import construction as c, recherche as r, reglages

    assert r.reglage() == {"objectifs": {}, "planetes": []} and not r.a_lancer()
    c.enregistrer_catalogue([{"cp": "1", "nom": "A", "coord": "[1:1:1]", "batiments": []}, {"cp": "2", "nom": "B", "coord": "[1:1:2]", "batiments": []}])
    r.enregistrer({"niveau-121": "12", "niveau-120": " 15 ", "niveau-113": ""}, ["2", "1"])
    assert r.reglage() == {"objectifs": {"121": 12, "120": 15}, "planetes": ["1", "2"]}  # ordre de la liste des planètes
    assert r.a_lancer()
    for mauvais in ("0", "201", "abc", "-3", "1.5"):
        with pytest.raises(reglages.ErreurReglages):
            r.enregistrer({"niveau-121": mauvais}, ["1"])
    with pytest.raises(reglages.ErreurReglages):
        r.enregistrer({"niveau-121": "12"}, ["99"])  # planète jamais lue dans le jeu
    assert r.reglage()["objectifs"] == {"121": 12, "120": 15}  # rien n'a été écrit par les refus


def test_recherche_valeurs_invalides_du_fichier_ignorees(client):
    from bogam import recherche as r, reglages

    reglages._ecrire_fichier(r.FICHIER, {"objectifs": {"121": 0, "120": "9", "113": True, "999": 5, "122": 30}, "planetes": ["1", "x", 2, "1"]})
    assert r.reglage() == {"objectifs": {"122": 30}, "planetes": ["1", "2"]}


class _PageRech:
    """Fausse page : `etats` = lectures successives (technologies, file) ; enregistre les clics."""

    def __init__(self, etats, clics):
        self.etats, self.clics, self.url = iter(etats), clics, "https://s1-fr.ogame.gameforge.com/game/index.php"

    async def goto(self, adresse, **_): self.adresse = adresse
    async def wait_for_timeout(self, _): pass
    async def close(self): pass

    def locator(self, selecteur):
        page = self

        class L:
            async def count(self): return 1
            async def click(self, **_): page.clics.append(selecteur)

        return L()


class _ContexteRech:
    def __init__(self, etats):
        self.clics = []
        self.page = _PageRech(etats, self.clics)

    async def new_page(self): return self.page


def _preparer_recherche(monkeypatch, etats, planetes=("1",)):
    from bogam import construction as c, recherche as r

    r.journal.clear(); r._derniere_decision.clear()
    c.enregistrer_catalogue([{"cp": cp, "nom": f"P{cp}", "coord": "[1:1:1]", "batiments": []} for cp in ("1", "2")])
    r.enregistrer({"niveau-121": "12", "niveau-120": "13"}, list(planetes))
    contexte = _ContexteRech(etats)

    async def lire(page): return next(page.etats)
    async def sans_pause(*_, **__): pass
    async def recharger(page): pass

    monkeypatch.setattr(r, "lire_page", lire)
    monkeypatch.setattr(r.humain, "pause", sans_pause)
    monkeypatch.setattr(r.construction, "recharger", recharger)
    return contexte


def test_recherche_passage_lance_une_recherche_et_verifie(client, monkeypatch):
    import asyncio
    from bogam import recherche as r

    contexte = _preparer_recherche(monkeypatch, [
        {"technologies": [_tech("120", 13), _tech("121", 11)], "file": "libre"},  # lecture avant le clic (120 est à son objectif)
        {"technologies": [_tech("120", 13), _tech("121", 11, statut="active")], "file": "occupee"},  # après le clic
    ])
    assert asyncio.run(r.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert contexte.clics == ["li.technology[data-technology='121'] button.upgrade"]  # jamais le bouton « +5 »
    assert any("recherche lancée (en cours)" in ligne for ligne in r.journal)
    assert r.etat_niveaux["niveaux"]["121"] == 11


def test_recherche_passage_file_occupee_n_essaie_pas_les_autres_planetes(client, monkeypatch):
    import asyncio
    from bogam import recherche as r

    contexte = _preparer_recherche(monkeypatch, [{"technologies": [_tech("121", 11)], "file": "occupee"}], planetes=("1", "2"))
    assert asyncio.run(r.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert contexte.clics == [] and any("déjà en cours" in ligne for ligne in r.journal)  # un seul etat consommé, pas d'erreur


def test_recherche_passage_essaie_la_planete_suivante_si_pas_assez_de_ressources(client, monkeypatch):
    import asyncio
    from bogam import recherche as r

    contexte = _preparer_recherche(monkeypatch, [
        {"technologies": [_tech("121", 11, statut="off", bouton=False)], "file": "libre"},  # planète 1 : trop pauvre
        {"technologies": [_tech("121", 11)], "file": "libre"},  # planète 2 : possible
        {"technologies": [_tech("121", 11, statut="active")], "file": "occupee"},
    ], planetes=("1", "2"))
    assert asyncio.run(r.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert len(contexte.clics) == 1


def test_recherche_passage_clic_sans_effet_est_signale_et_non_repete(client, monkeypatch):
    import asyncio
    from bogam import recherche as r

    libre = {"technologies": [_tech("121", 11)], "file": "libre"}
    contexte = _preparer_recherche(monkeypatch, [libre, libre, libre, libre], planetes=("1", "2"))
    assert asyncio.run(r.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert len(contexte.clics) == 1  # pas de second clic sur l'autre planète
    assert any("à vérifier dans le jeu" in ligne for ligne in r.journal)


def test_recherche_passage_session_perdue_remonte(client, monkeypatch):
    import asyncio
    import pytest
    from bogam import recherche as r

    contexte = _preparer_recherche(monkeypatch, [])
    contexte.page.url = "https://lobby.ogame.gameforge.com/"
    with pytest.raises(r.construction.SessionPerdue):
        asyncio.run(r.passage(contexte, "s1-fr.ogame.gameforge.com"))


def test_recherche_page_et_enregistrement_par_la_page(client):
    from bogam import construction as c, recherche as r

    cl, _, _ = client
    page = cl.get("/reglages?section=recherche")
    assert page.status_code == 200 and "Technologie à ions" in page.text and "Aucune planète connue" in page.text
    assert "commune à toutes les" in page.text
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]", "batiments": []}])
    assert 'name="planete" value="1"' in cl.get("/reglages?section=recherche").text
    ok = cl.post("/reglages/recherche", data={"niveau-121": "12", "planete": ["1"]}, follow_redirects=False)
    assert ok.status_code == 303 and r.reglage() == {"objectifs": {"121": 12}, "planetes": ["1"]}
    refus = cl.post("/reglages/recherche", data={"niveau-121": "beaucoup", "planete": ["1"]})
    assert refus.status_code == 400 and "Technologie à ions" in refus.text and "Rien n'a été enregistré" in refus.text
    assert 'value="beaucoup"' in refus.text  # la saisie refusée reste affichée
    assert r.reglage()["objectifs"] == {"121": 12}


def test_recherche_interrupteur_et_delai_comme_les_autres_fonctionnalites(client):
    from bogam import fonctionnalites as f

    cl, _, _ = client
    assert f.etat("recherche") == {"actif": False, "delai_min": 600, "delai_max": 600}  # éteinte par défaut
    r = cl.post("/reglages/fonctionnalites/recherche", data={"actif": "1", "h_min": "0", "m_min": "20", "h_max": "0", "m_max": "40"}, follow_redirects=False)
    assert r.status_code == 303 and f.etat("recherche") == {"actif": True, "delai_min": 1200, "delai_max": 2400}
    assert "Recherche" in cl.get("/reglages").text  # présent dans le menu


def test_recherche_la_boucle_respecte_l_interrupteur_et_le_delai(client, monkeypatch):
    import asyncio
    from bogam import construction, recherche, ecran as module, fonctionnalites

    construction.enregistrer_catalogue([{"cp": "1", "nom": "A", "coord": "[1:1:1]", "batiments": []}])
    recherche.enregistrer({"niveau-121": "12"}, ["1"])
    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(fonctionnalites, "delai", lambda _id: 100.0)
    passages = []

    async def faux_passage(contexte, hote): passages.append(hote); return 1

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.recherche, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_recherche(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteinte par défaut
    fonctionnalites.enregistrer("recherche", {"actif": "1", "h_min": "0", "m_min": "10", "h_max": "0", "m_max": "10"})
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]  # un seul : le délai de 100 s n'est pas écoulé
    assert fonctionnalites._suivi["recherche"]["resume"] == "1 recherche(s) lancée(s)"
    fonctionnalites.reinitialiser_suivi()


# --- Recherches de formes de vie, une file par planète (GRAZI-80) ------------------------------


def _rv(ident, nom, niveau, statut="on", bouton=True):
    from bogam import recherche_vie as v

    return {"id": ident, "emplacement": v.emplacement_depuis_id(ident), "nom": nom, "niveau": niveau, "statut": statut, "bouton": bouton}


CATALOGUE_VIE = [
    {"cp": "1", "nom": "G2-98", "coord": "[2:98:15]", "recherches": [
        {"id": "14204", "emplacement": "1-4", "nom": "Faisceau", "niveau": 13},
        {"id": "12216", "emplacement": "3-4", "nom": "Bouclier", "niveau": 7}]},
    {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]", "recherches": [
        {"id": "13209", "emplacement": "2-3", "nom": "Révision croiseur", "niveau": 0},
        {"id": "11204", "emplacement": "1-4", "nom": "Autre nom, même emplacement", "niveau": 13}]},
]


def test_recherche_vie_choisit_dans_l_ordre_de_la_page_sous_l_objectif(client):
    from bogam import recherche_vie as v

    page = [_rv("14204", "Faisceau", 13), _rv("12216", "Bouclier", 7)]
    choix, raison = v.choisir(page, {"1-4": 14, "3-4": 9}, "libre")
    assert choix["id"] == "14204" and "13 → 14" in raison and "Niveau 1, emplacement 4" in raison
    choix, _ = v.choisir(page, {"1-4": 13, "3-4": 9}, "libre")  # le premier est à son objectif
    assert choix["id"] == "12216"


def test_recherche_vie_ne_lance_rien_si_la_file_de_la_planete_est_occupee_meme_si_le_bouton_est_la(client):
    """OBSERVÉ : pendant une recherche, les autres gardent data-status="on" et leur bouton."""
    from bogam import recherche_vie as v

    page = [_rv("14204", "Faisceau", 13)]
    assert v.choisir(page, {"1-4": 20}, "occupee")[0] is None
    assert v.choisir(page, {"1-4": 20}, "inconnue")[0] is None  # file illisible : on ne tente rien
    assert "atteints" in v.choisir(page, {"1-4": 13}, "libre")[1]
    choix, raison = v.choisir([_rv("14204", "Faisceau", 13, "disabled", False)], {"1-4": 20}, "libre")
    assert choix is None and "pas assez de ressources" in raison


def test_recherche_vie_l_objectif_suit_l_emplacement_pas_le_nom_ni_l_identifiant(client):
    from bogam import recherche_vie as v

    # même emplacement (niveau 1, 4ᵉ), autre forme de vie : autre identifiant et autre nom, le réglage s'applique quand même
    page = [{"id": "11204", "emplacement": "1-4", "nom": "Un tout autre nom", "niveau": 5, "statut": "on", "bouton": True}]
    choix, _ = v.choisir(page, {"1-4": 6}, "libre")
    assert choix["id"] == "11204"
    assert v.choisir(page, {"1-3": 6}, "libre")[0] is None  # un autre emplacement n'est pas concerné
    # page qui n'a pas la forme 3 × 6 : emplacement vide, on ne devine rien
    sans = [{**page[0], "emplacement": ""}]
    choix, raison = v.choisir(sans, {"1-4": 6}, "libre")
    assert choix is None and "forme attendue" in raison


def test_recherche_vie_emplacement_depuis_l_ancien_identifiant(client):
    from bogam import recherche_vie as v

    assert [v.emplacement_depuis_id(i) for i in ("13201", "14206", "12207", "11212", "13213", "14218")] == ["1-1", "1-6", "2-1", "2-6", "3-1", "3-6"]
    assert [v.emplacement_depuis_id(i) for i in ("14200", "14219", "abc", "", "142")] == ["", "", "", "", ""]
    assert v.emplacement_valide("2-3") and not any(v.emplacement_valide(x) for x in ("0-1", "4-1", "1-7", "13209", "", None))


def test_recherche_vie_anciens_reglages_par_identifiant_sont_convertis_en_emplacements(client):
    from bogam import construction as c, recherche_vie as v

    c._ecrire(v.FICHIER_OBJECTIFS, {"planetes": {"1": {"14204": 15, "12216": 9}, "2": {"13209": 2, "2-3": 4}}})
    assert v.objectifs() == {"1": {"1-4": 15, "3-4": 9}, "2": {"2-3": 4}}  # l'emplacement l'emporte sur l'ancienne clé
    c._ecrire(v.FICHIER_CATALOGUE, {"lu_le": "x", "planetes": [{"cp": "1", "nom": "A", "coord": "[1:1:1]", "recherches": [
        {"id": "14204", "nom": "Faisceau", "niveau": 13}, {"id": "99999", "nom": "Inconnu", "niveau": 1}]}]})
    assert v.catalogue()["planetes"][0]["recherches"] == [{"id": "14204", "emplacement": "1-4", "nom": "Faisceau", "niveau": 13}]


def test_recherche_vie_objectifs_enregistres_relus_et_valeurs_invalides_refusees(client):
    import pytest
    from bogam import construction as c, recherche_vie as v, reglages

    v.enregistrer_catalogue(CATALOGUE_VIE)
    v.enregistrer_objectifs({"emplacement-1-1-4": "15", "emplacement-2-2-3": "", "emplacement-9-1-4": "5", "emplacement-1-2-2": "5",
                             "emplacement-1-4-1": "5", "niveau-1-14204": "7", "autre": "3"})
    assert v.objectifs() == {"1": {"1-4": 15}}  # case vide, planète, emplacement et ancienne clé inconnus : ignorés
    assert v.a_lancer()
    with pytest.raises(reglages.ErreurReglages) as e:
        v.enregistrer_objectifs({"emplacement-1-1-4": "beaucoup"})
    assert "Niveau 1, emplacement 4" in e.value.messages[0]
    assert v.objectifs() == {"1": {"1-4": 15}}  # rien n'a été modifié
    c._ecrire(v.FICHIER_OBJECTIFS, {"planetes": {"1": {"1-4": 0, "3-4": "x", "2-3": True, "5": 500}, "2": "n'importe quoi"}})
    assert v.objectifs() == {} and not v.a_lancer()


def test_recherche_vie_matrice_une_ligne_par_emplacement_et_cellule_vide_si_absente(client):
    from bogam import recherche_vie as v

    m = v.matrice({"planetes": CATALOGUE_VIE}, {"1": {"1-4": 15}}, {"emplacement-2-2-3": "abc"})
    assert [p["cp"] for p in m["planetes"]] == ["1", "2"]
    assert [g["titre"] for g in m["groupes"]] == ["Niveau 1", "Niveau 2", "Niveau 3"]  # un groupe par niveau
    assert [[l["id"] for l in g["lignes"]] for g in m["groupes"]] == [["1-4"], ["2-3"], ["3-4"]]  # seuls les emplacements lus
    assert [l["nom"] for g in m["groupes"] for l in g["lignes"]] == ["Emplacement 4", "Emplacement 3", "Emplacement 4"]
    niveau1, niveau2, niveau3 = (g["lignes"][0] for g in m["groupes"])
    assert [c["objectif"] if c else None for c in niveau1["cellules"]] == [15, ""]
    assert niveau1["cellules"][1]["titre"] == "Autre nom, même emplacement"  # le nom n'est qu'une info : autre planète, autre nom
    assert niveau2["cellules"][0] is None and niveau3["cellules"][1] is None
    assert niveau2["cellules"][1]["objectif"] == "abc"  # saisie refusée gardée à l'écran
    assert v.matrice({"planetes": []}, {})["groupes"] == []


class _PageVie:
    """Fausse page : `etats` = lectures successives ; enregistre les clics et les adresses ouvertes."""

    def __init__(self, etats, clics):
        self.etats, self.clics, self.adresses, self.url = iter(etats), clics, [], "https://s1-fr.ogame.gameforge.com/game/index.php"

    async def goto(self, adresse, **_): self.adresses.append(adresse)
    async def wait_for_timeout(self, _): pass
    async def close(self): pass

    def locator(self, selecteur):
        page = self

        class L:
            async def count(self): return 1
            async def click(self, **_): page.clics.append((page.adresses[-1].rsplit("cp=", 1)[-1], selecteur))

        return L()


class _ContexteVie:
    def __init__(self, etats):
        self.clics = []
        self.page = _PageVie(etats, self.clics)

    async def new_page(self): return self.page


def _preparer_vie(monkeypatch, etats, objectifs):
    from bogam import recherche_vie as v

    v.journal.clear(); v._derniere_decision.clear()
    v.enregistrer_catalogue(CATALOGUE_VIE)
    v.enregistrer_objectifs(objectifs)
    contexte = _ContexteVie(etats)

    async def lire(page): return next(page.etats)
    async def sans_pause(*_, **__): pass
    async def recharger(page): pass

    monkeypatch.setattr(v, "lire_page", lire)
    monkeypatch.setattr(v.humain, "pause", sans_pause)
    monkeypatch.setattr(v.construction, "recharger", recharger)
    return contexte


def test_recherche_vie_passage_lance_une_recherche_par_planete_et_verifie(client, monkeypatch):
    import asyncio
    from bogam import recherche_vie as v

    contexte = _preparer_vie(monkeypatch, [
        {"recherches": [_rv("14204", "Faisceau", 13), _rv("12216", "Bouclier", 7)], "file": "libre"},  # planète 1, avant le clic
        {"recherches": [_rv("14204", "Faisceau", 13, "active"), _rv("12216", "Bouclier", 7)], "file": "occupee"},  # après
        {"recherches": [_rv("13209", "Révision croiseur", 0)], "file": "libre"},  # planète 2, avant le clic
        {"recherches": [_rv("13209", "Révision croiseur", 0, "active")], "file": "occupee"},  # après
    ], {"emplacement-1-1-4": "14", "emplacement-1-3-4": "9", "emplacement-2-2-3": "1"})
    assert asyncio.run(v.passage(contexte, "s1-fr.ogame.gameforge.com")) == 2  # files indépendantes : une par planète
    assert contexte.clics == [("1", "li.technology[data-technology='14204'] button.upgrade"),
                              ("2", "li.technology[data-technology='13209'] button.upgrade")]  # jamais le bouton « +5 »
    assert sum("recherche lancée (en cours)" in ligne for ligne in v.journal) == 2
    assert "component=lfresearch&cp=1" in contexte.page.adresses[1]


def test_recherche_vie_passage_planete_occupee_n_empeche_pas_les_autres(client, monkeypatch):
    import asyncio
    from bogam import recherche_vie as v

    contexte = _preparer_vie(monkeypatch, [
        {"recherches": [_rv("14204", "Faisceau", 13)], "file": "occupee"},  # planète 1 : déjà une recherche
        {"recherches": [_rv("13209", "Révision croiseur", 0)], "file": "libre"},  # planète 2 : libre
        {"recherches": [_rv("13209", "Révision croiseur", 0, "active")], "file": "occupee"},
    ], {"emplacement-1-1-4": "20", "emplacement-2-2-3": "1"})
    assert asyncio.run(v.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert [c[0] for c in contexte.clics] == ["2"]
    assert any("G2-98 : rien à rechercher — une recherche est déjà en cours" in ligne for ligne in v.journal)


def test_recherche_vie_passage_clic_sans_effet_signale_et_ligne_non_repetee(client, monkeypatch):
    import asyncio
    from bogam import recherche_vie as v

    libre = {"recherches": [_rv("14204", "Faisceau", 13)], "file": "libre"}
    contexte = _preparer_vie(monkeypatch, [libre, libre, libre], {"emplacement-1-1-4": "20"})
    assert asyncio.run(v.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert len(contexte.clics) == 1 and any("à vérifier dans le jeu" in ligne for ligne in v.journal)
    occupee = {"recherches": [_rv("14204", "Faisceau", 13)], "file": "occupee"}
    contexte = _preparer_vie(monkeypatch, [occupee] * 3, {"emplacement-1-1-4": "20"})
    for _ in range(3):
        contexte.page.etats = iter([occupee])
        asyncio.run(v.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert sum("déjà en cours" in ligne for ligne in v.journal) == 1  # trois passages identiques : une seule ligne


def test_recherche_vie_passage_session_perdue_remonte(client, monkeypatch):
    import asyncio
    import pytest
    from bogam import recherche_vie as v

    contexte = _preparer_vie(monkeypatch, [], {"emplacement-1-1-4": "20"})
    contexte.page.url = "https://lobby.ogame.gameforge.com/"
    with pytest.raises(v.construction.SessionPerdue):
        asyncio.run(v.passage(contexte, "s1-fr.ogame.gameforge.com"))
    with pytest.raises(v.construction.SessionPerdue):
        asyncio.run(v.lire_tout(contexte, "s1-fr.ogame.gameforge.com"))


def test_recherche_vie_lecture_enregistre_le_catalogue(client, monkeypatch):
    import asyncio
    from bogam import recherche_vie as v

    contexte = _ContexteVie([
        {"recherches": [_rv("14204", "Faisceau", 13), {**_rv("14205", "Sans niveau", None)}], "file": "libre"},
        {"recherches": [_rv("13209", "Révision croiseur", 0)], "file": "libre"},
    ])

    async def lire(page): return next(page.etats)
    async def planetes(page): return [{"cp": "1", "nom": "A", "coord": "[1:1:1]"}, {"cp": "2", "nom": "B", "coord": "[1:1:2]"}]
    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(v, "lire_page", lire)
    monkeypatch.setattr(v.construction, "lire_planetes", planetes)
    monkeypatch.setattr(v.humain, "pause", sans_pause)
    assert asyncio.run(v.lire_tout(contexte, "s1-fr.ogame.gameforge.com")) == 2
    cat = v.catalogue()["planetes"]
    assert [p["cp"] for p in cat] == ["1", "2"] and cat[0]["recherches"] == [{"id": "14204", "emplacement": "1-4", "nom": "Faisceau", "niveau": 13}]
    assert cat[1]["recherches"][0]["id"] == "13209" and v.catalogue()["lu_le"]


def test_recherche_vie_page_et_enregistrement_par_la_page(client):
    from bogam import recherche_vie as v

    cl, _, _ = client
    page = cl.get("/reglages?section=recherche_vie")
    assert page.status_code == 200 and "Lire mes recherches dans le jeu" in page.text and "Recherches formes de vie" in page.text
    assert 'class="matrice"' not in page.text  # rien lu : pas de tableau
    v.enregistrer_catalogue(CATALOGUE_VIE)
    page = cl.get("/reglages?section=recherche_vie")
    assert 'class="matrice"' in page.text and 'name="emplacement-1-1-4"' in page.text and 'id="form-recherche-vie"' in page.text
    assert 'action="/reglages/recherche_vie"' in page.text and "Emplacement 3" in page.text and 'title="Révision croiseur"' in page.text
    ok = cl.post("/reglages/recherche_vie", data={"emplacement-1-1-4": "15"}, follow_redirects=False)
    assert ok.status_code == 303 and v.objectifs() == {"1": {"1-4": 15}}
    refus = cl.post("/reglages/recherche_vie", data={"emplacement-1-1-4": "beaucoup"})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text and 'value="beaucoup"' in refus.text
    assert v.objectifs() == {"1": {"1-4": 15}}
    assert "Recherches formes de vie" in cl.get("/reglages").text  # présent dans le menu
    # la page des constructions utilise toujours le même tableau
    from bogam import construction as c

    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]", "batiments": [
        {"id": "1", "nom": "Mine de métal", "page": "supplies", "niveau": 10}]}])
    constructions = cl.get("/reglages?section=constructions").text
    assert 'id="form-constructions"' in constructions and ">Bâtiment<" in constructions and 'name="niveau-1-1"' in constructions


def test_recherche_vie_lecture_demandee_seulement_si_le_jeu_est_ouvert(client):
    from bogam import ecran as module

    cl, _, _ = client
    e = module.Ecran()
    assert e.demander_lecture_vie() is False and e._lecture_vie_demandee is False
    class Navigateur:
        def is_connected(self): return True

    e._navigateur, e.hote_jeu = Navigateur(), "s1-fr.ogame.gameforge.com"
    assert e.demander_lecture_vie() is True and e._lecture_vie_demandee is True


def test_recherche_vie_interrupteur_et_delai_comme_les_autres_fonctionnalites(client):
    from bogam import fonctionnalites as f

    cl, _, _ = client
    assert f.etat("recherche_vie") == {"actif": False, "delai_min": 600, "delai_max": 600}  # éteinte par défaut
    r = cl.post("/reglages/fonctionnalites/recherche_vie", data={"actif": "1", "h_min": "0", "m_min": "20", "h_max": "0", "m_max": "40"}, follow_redirects=False)
    assert r.status_code == 303 and f.etat("recherche_vie") == {"actif": True, "delai_min": 1200, "delai_max": 2400}
    assert f.etat("recherche") == {"actif": False, "delai_min": 600, "delai_max": 600}  # l'autre recherche n'est pas touchée


def test_recherche_vie_la_boucle_respecte_l_interrupteur_le_delai_et_la_lecture(client, monkeypatch):
    import asyncio
    from bogam import ecran as module, fonctionnalites, recherche_vie

    recherche_vie.enregistrer_catalogue(CATALOGUE_VIE)
    recherche_vie.enregistrer_objectifs({"emplacement-1-1-4": "15"})
    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(fonctionnalites, "delai", lambda _id: 100.0)
    passages, lectures = [], []

    async def faux_passage(contexte, hote): passages.append(hote); return 1
    async def fausse_lecture(contexte, hote): lectures.append(hote); return 3

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.recherche_vie, "passage", faux_passage)
    monkeypatch.setattr(module.recherche_vie, "lire_tout", fausse_lecture)

    async def scenario(lecture=False):
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"
        e._lecture_vie_demandee = lecture

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_recherche_vie(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteinte par défaut
    asyncio.run(scenario(lecture=True))
    assert lectures == ["s288-fr.ogame.gameforge.com"] and passages == []  # une lecture demandée passe toujours, sans passage
    fonctionnalites.enregistrer("recherche_vie", {"actif": "1", "h_min": "0", "m_min": "10", "h_max": "0", "m_max": "10"})
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]  # un seul : le délai de 100 s n'est pas écoulé
    assert fonctionnalites._suivi["recherche_vie"]["resume"] == "1 recherche(s) lancée(s)"
    fonctionnalites.reinitialiser_suivi()


# --- Découverte des formes de vie / artefacts (GRAZI-85) ----------------------------------------------


def _systeme(libres=(), moi="KameGrazi", galaxie=2, systeme=179, avertissement=False, utilises=9, maxi=26, **extra):
    """Une lecture de la vue Galaxie : 15 positions ; `libres` ont un lien de découverte ; la 15 est à moi."""
    lignes = []
    for p in range(1, 16):
        lignes.append({"position": p, "lien": p in libres or p == 15, "joueur": moi if p == 15 else "",
                       "raison": "" if p in libres or p == 15 else "Un vaisseau d'exploration est déjà en route pour cette planète."})
    return {"galaxie": galaxie, "systeme": systeme, "moi": moi, "avertissement": avertissement, "systemes_max": 499,
            "slots_utilises": utilises, "slots_max": maxi, "lignes": lignes, **extra}


def test_decouverte_vie_lit_les_positions_proposees_dans_l_ordre_sans_mes_planetes(client):
    from bogam import decouverte_vie as d

    assert d.lire_positions(_systeme(libres=(9, 1, 3)), 2, 179) == ([1, 3, 9], "")  # la position 15 (ma planète) n'est jamais visée
    assert d.lire_positions(_systeme(libres=()), 2, 179) == ([], "")  # tout est bloqué ou en route : on passera au système suivant


def test_decouverte_vie_ne_decide_rien_si_la_page_est_illisible_ou_incoherente(client):
    from bogam import decouverte_vie as d

    assert d.lire_positions(None, 2, 179)[0] is None and "n'a pas pu être lue" in d.lire_positions({"lignes": []}, 2, 179)[1]
    positions, raison = d.lire_positions(_systeme(libres=(1,), systeme=98), 2, 179)
    assert positions is None and "au lieu de 2:179" in raison
    positions, raison = d.lire_positions(_systeme(libres=(1,), avertissement=True), 2, 179)
    assert positions is None and "confirmation" in raison
    vide = {"galaxie": 2, "systeme": 179, "moi": "KameGrazi", "avertissement": False,  # lignes présentes mais cellules encore vides
            "lignes": [{"position": p, "lien": False, "joueur": "", "raison": ""} for p in range(1, 16)]}
    positions, raison = d.lire_positions(vide, 2, 179)
    assert positions is None and "ne propose aucune découverte" in raison


def test_decouverte_vie_slots_libres_et_systeme_suivant(client):
    from bogam import decouverte_vie as d

    assert d.slots_libres(_systeme(utilises=9, maxi=26)) == 17 and d.slots_libres(_systeme(utilises=30, maxi=26)) == 0
    assert d.slots_libres({"slots_utilises": None, "slots_max": 26}) is None and d.slots_libres(None) is None
    assert d.suivant(179, 499) == 180 and d.suivant(499, 499) == 1  # après le dernier système : retour au premier


def test_decouverte_vie_reglages_une_planete_un_maximum_valeurs_invalides_refusees(client):
    from bogam import construction as c, decouverte_vie as d, reglages

    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}, {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]"}])
    assert d.reglage() == {"planete": "", "max_slots": 1} and not d.a_lancer()
    d.enregistrer({"planete": "2", "max_slots": "4"})
    assert d.reglage() == {"planete": "2", "max_slots": 4} and d.a_lancer()
    d.enregistrer({"planete": "2", "max_slots": ""})
    assert d.reglage()["max_slots"] == 1  # case vide : 1
    d.enregistrer({"planete": "2", "max_slots": "4"})
    for mauvais in ({"planete": "2", "max_slots": "0"}, {"planete": "2", "max_slots": "100"}, {"planete": "2", "max_slots": "beaucoup"},
                    {"planete": "99", "max_slots": "3"}):
        try:
            d.enregistrer(mauvais)
            assert False, mauvais
        except reglages.ErreurReglages:
            pass
    assert d.reglage() == {"planete": "2", "max_slots": 4}  # rien n'a été écrasé par les refus
    d.enregistrer({"planete": "", "max_slots": "4"})
    assert not d.a_lancer()  # aucune planète : rien n'est envoyé


def test_decouverte_vie_ancien_reglage_plusieurs_planetes_est_repris(client):
    from bogam import decouverte_vie as d, reglages

    reglages._ecrire_fichier(d.FICHIER, {"planetes": ["33645123", "2"], "max_par_planete": {"33645123": 3}})
    assert d.reglage() == {"planete": "33645123", "max_slots": 3}


def test_decouverte_vie_changer_de_planete_remet_le_parcours_a_zero(client):
    from bogam import construction as c, decouverte_vie as d

    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}, {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]"}])
    d.enregistrer({"planete": "2", "max_slots": "2"})
    d.noter_curseur("2", 2, 250)
    assert d.curseur("2", 2, 179) == 250
    d.enregistrer({"planete": "2", "max_slots": "3"})  # même planète : le parcours continue
    assert d.curseur("2", 2, 179) == 250
    d.enregistrer({"planete": "1", "max_slots": "3"})  # autre planète : on repart de son système
    assert d.curseur("1", 2, 98) == 98 and d.curseur("2", 2, 179) == 179


class _PageDecouverte:
    """Fausse page : enregistre les adresses ouvertes."""

    def __init__(self):
        self.adresses, self.url = [], "https://s1-fr.ogame.gameforge.com/game/index.php"

    async def goto(self, adresse, **_): self.adresses.append(adresse)
    async def close(self): pass


class _ContexteDecouverte:
    def __init__(self):
        self.page = _PageDecouverte()

    async def new_page(self): return self.page


def _preparer_decouverte(monkeypatch, systemes, max_slots, confirmees=None, cp="2"):
    """`systemes` : {numéro de système: lecture de la vue Galaxie}. Une position envoyée devient indisponible comme dans le jeu."""
    from bogam import construction as c, decouverte_vie as d

    d.journal.clear(); d._derniere_decision.clear()
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}, {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]"}])
    d.enregistrer({"planete": cp, "max_slots": str(max_slots)})
    c._ecrire(d.FICHIER_CURSEUR, {})
    contexte = _ContexteDecouverte()
    ouverts, envois = [], []

    async def ouvrir(page, hote, cp_, galaxie, systeme):
        ouverts.append(systeme)
        page.adresses.append(d.adresse_systeme(hote, cp_, galaxie, systeme))
        return systemes.get(systeme, _systeme(libres=(), systeme=systeme))

    async def envoyer(page, position):
        envois.append((ouverts[-1], position))
        return confirmees is None or (ouverts[-1], position) in confirmees

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(d, "ouvrir_systeme", ouvrir)
    monkeypatch.setattr(d, "envoyer_une", envoyer)
    monkeypatch.setattr(d.humain, "pause", sans_pause)
    return contexte, ouverts, envois


def test_decouverte_vie_passage_parcourt_les_systemes_un_a_un_et_s_arrete_au_maximum(client, monkeypatch):
    import asyncio
    from bogam import decouverte_vie as d

    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {
        179: _systeme(libres=(1, 2), systeme=179), 180: _systeme(libres=(), systeme=180), 181: _systeme(libres=(3, 4, 5), systeme=181),
    }, max_slots=4)
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 4
    assert ouverts == [179, 180, 181] and envois == [(179, 1), (179, 2), (181, 3), (181, 4)]  # le 180 est sauté : rien de proposé
    assert "component=galaxy&cp=2&galaxy=2&system=181" in contexte.page.adresses[-1]
    assert d.curseur("2", 2, 179) == 181  # le 5 reste à faire : la boucle suivante reprend dans ce système
    assert any("reprise au système 2:181" in ligne for ligne in d.journal) and sum("vaisseau d'exploration envoyé" in l for l in d.journal) == 4


def test_decouverte_vie_passage_reprend_la_ou_la_boucle_precedente_s_est_arretee(client, monkeypatch):
    import asyncio
    from bogam import decouverte_vie as d

    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {
        181: _systeme(libres=(5,), systeme=181), 182: _systeme(libres=(1, 2), systeme=182)}, max_slots=2)
    d.noter_curseur("2", 2, 181)
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 2
    assert ouverts == [181, 182] and envois == [(181, 5), (182, 1)]
    assert d.curseur("2", 2, 179) == 182  # le 182 a encore la position 2


def test_decouverte_vie_passage_revient_au_systeme_un_apres_le_dernier(client, monkeypatch):
    import asyncio
    from bogam import decouverte_vie as d

    contexte, ouverts, _ = _preparer_decouverte(monkeypatch, {1: _systeme(libres=(7,), systeme=1)}, max_slots=1)
    d.noter_curseur("2", 2, 499)
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert ouverts == [499, 1]  # 499 : rien à envoyer, puis retour au 1


def test_decouverte_vie_passage_ne_depasse_pas_les_slots_libres_du_compte(client, monkeypatch):
    import asyncio
    from bogam import decouverte_vie as d

    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {
        179: _systeme(libres=(1, 2, 3), systeme=179, utilises=24, maxi=26)}, max_slots=10)
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 2  # 2 slots libres seulement
    assert envois == [(179, 1), (179, 2)] and d.curseur("2", 2, 179) == 179
    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {179: _systeme(libres=(1,), systeme=179, utilises=26, maxi=26)}, max_slots=10)
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0 and envois == []
    assert any("tous les slots de flotte du compte sont pris" in ligne for ligne in d.journal)


def test_decouverte_vie_passage_s_arrete_si_le_jeu_ne_confirme_pas_et_ne_passe_pas_au_suivant(client, monkeypatch):
    import asyncio
    from bogam import decouverte_vie as d

    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {179: _systeme(libres=(1, 2, 3), systeme=179)}, max_slots=5, confirmees={(179, 1)})
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert envois == [(179, 1), (179, 2)] and ouverts == [179] and d.curseur("2", 2, 179) == 179
    assert any("n'a pas confirmé l'envoi" in ligne for ligne in d.journal)


def test_decouverte_vie_passage_page_illisible_n_avance_pas_et_session_perdue_remonte(client, monkeypatch):
    import asyncio
    import pytest
    from bogam import decouverte_vie as d

    vide = {"galaxie": 2, "systeme": 179, "moi": "KameGrazi", "avertissement": False, "slots_utilises": 9, "slots_max": 26,
            "lignes": [{"position": p, "lien": False, "joueur": "", "raison": ""} for p in range(1, 16)]}
    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {179: vide}, max_slots=2)
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert ouverts == [179] and d.curseur("2", 2, 179) == 179 and any("ne propose aucune découverte" in l for l in d.journal)
    reel = d.ouvrir_systeme  # la vraie lecture : la page affiche le lobby, donc la session est perdue
    contexte, _, _ = _preparer_decouverte(monkeypatch, {}, max_slots=2)
    monkeypatch.setattr(d, "ouvrir_systeme", reel)
    contexte.page.url = "https://lobby.ogame.gameforge.com/"
    with pytest.raises(d.construction.SessionPerdue):
        asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com"))


def test_decouverte_vie_passage_au_plus_60_systemes_par_boucle(client, monkeypatch):
    import asyncio
    from bogam import decouverte_vie as d

    contexte, ouverts, envois = _preparer_decouverte(monkeypatch, {}, max_slots=1)  # tout est bloqué partout
    assert asyncio.run(d.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert len(ouverts) == d.MAX_SYSTEMES_PAR_PASSAGE and ouverts[0] == 179 and d.curseur("2", 2, 179) == 179 + d.MAX_SYSTEMES_PAR_PASSAGE


def test_decouverte_vie_page_et_enregistrement_par_la_page(client):
    from bogam import construction as c, decouverte_vie as d

    cl, _, _ = client
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    page = cl.get("/reglages?section=decouverte_vie")
    assert page.status_code == 200 and 'action="/reglages/decouverte_vie"' in page.text and "G2-98" in page.text
    assert "artefacts" in page.text and "Forcer le passage" in page.text and 'name="max_slots"' in page.text
    assert 'name="planete"' in page.text and 'type="checkbox" name="planete"' not in page.text  # une seule planète : liste déroulante
    ok = cl.post("/reglages/decouverte_vie", data={"planete": "1", "max_slots": "3"}, follow_redirects=False)
    assert ok.status_code == 303 and d.reglage() == {"planete": "1", "max_slots": 3}
    assert '<option value="1" selected>' in cl.get("/reglages?section=decouverte_vie").text
    refus = cl.post("/reglages/decouverte_vie", data={"planete": "1", "max_slots": "beaucoup"})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text and 'value="beaucoup"' in refus.text
    assert d.reglage()["max_slots"] == 3


def test_decouverte_vie_interrupteur_delai_et_la_boucle(client, monkeypatch):
    import asyncio
    from bogam import construction as c, decouverte_vie, ecran as module, fonctionnalites

    f = fonctionnalites
    assert f.etat("decouverte_vie") == {"actif": False, "delai_min": 1800, "delai_max": 1800}  # éteinte par défaut
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    decouverte_vie.enregistrer({"planete": "1", "max_slots": "1"})
    f.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(f, "delai", lambda _id: 100.0)
    passages = []

    async def faux_passage(contexte, hote): passages.append(hote); return 2

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.decouverte_vie, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_decouverte_vie(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteinte
    f.enregistrer("decouverte_vie", {"actif": "1", "h_min": "0", "m_min": "10", "h_max": "0", "m_max": "10"})
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]  # un seul : le délai de 100 s n'est pas écoulé
    assert f._suivi["decouverte_vie"]["resume"] == "2 vaisseau(x) d'exploration envoyé(s)"
    f.reinitialiser_suivi()


# --- Bouton « Forcer le passage » (GRAZI-83) ---------------------------------------------------------


def _jeu_ouvert(appli, monkeypatch, ouvert=True):
    from bogam import ecran as module

    faux = module.Ecran()
    faux.hote_jeu = "s288-fr.ogame.gameforge.com" if ouvert else None
    monkeypatch.setattr(type(faux), "actif", property(lambda self: ouvert))
    monkeypatch.setattr(appli, "ecran", faux)


def test_bouton_forcer_est_a_cote_d_enregistrer_pour_les_fonctionnalites_a_delai(client):
    c, _, _ = client
    for section in ("surveillance", "constructions", "expeditions", "recherche", "recherche_vie"):
        page = c.get(f"/reglages?section={section}").text
        assert f'formaction="/reglages/fonctionnalites/{section}/forcer"' in page and "Forcer le passage" in page
        assert page.index("Enregistrer</button>") < page.index("Forcer le passage")
    assert "Forcer le passage" not in c.get("/reglages?section=lancement").text  # pas de délai : rien à forcer


def test_forcer_refuse_sans_rien_changer(client, monkeypatch):
    from bogam import construction, fonctionnalites as f

    c, appli, _ = client
    f.reinitialiser_suivi()
    assert c.post("/reglages/fonctionnalites/nimporte/forcer").status_code == 404
    assert c.post("/reglages/fonctionnalites/lancement/forcer").status_code == 400  # pas de délai
    r = c.post("/reglages/fonctionnalites/constructions/forcer")  # éteinte
    assert r.status_code == 400 and "éteinte" in r.text
    f.enregistrer("constructions", _carte())
    _jeu_ouvert(appli, monkeypatch, ouvert=False)
    r = c.post("/reglages/fonctionnalites/constructions/forcer", follow_redirects=False)
    assert r.headers["location"] == "/reglages?section=constructions&ok=jeu_ferme"
    _jeu_ouvert(appli, monkeypatch)
    r = c.post("/reglages/fonctionnalites/constructions/forcer")  # rien à construire
    assert r.status_code == 400 and "rien à faire" in r.text
    assert not f.forcage_demande("constructions")


def test_forcer_demande_un_passage_et_l_annonce(client, monkeypatch):
    from bogam import construction, fonctionnalites as f

    c, appli, _ = client
    f.reinitialiser_suivi()
    construction.enregistrer_catalogue(CATALOGUE_TEST)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    _jeu_ouvert(appli, monkeypatch)
    avant = f.etat("constructions")
    r = c.post("/reglages/fonctionnalites/constructions/forcer", data={"actif": "", "h_min": "9"}, follow_redirects=False)
    assert r.status_code == 303 and r.headers["location"] == "/reglages?section=constructions&ok=force"
    assert f.forcage_demande("constructions") and f.etat("constructions") == avant  # aucun réglage touché
    page = c.get(r.headers["location"]).text
    assert "Passage forcé demandé" in page and "Prochain passage : forcé" in page
    f.reinitialiser_suivi()


def test_forcage_oublie_apres_dix_minutes(client, monkeypatch):
    from bogam import fonctionnalites as f

    f.reinitialiser_suivi()
    f.forcer("recherche")
    assert f.forcage_demande("recherche")
    instant = f.time.monotonic()
    monkeypatch.setattr(f.time, "monotonic", lambda: instant + f.FORCAGE_VALIDITE + 1)
    assert not f.forcage_demande("recherche")
    f.reinitialiser_suivi()


def test_un_passage_force_n_attend_pas_le_delai(client, monkeypatch):
    from bogam import construction, ecran as module, fonctionnalites

    construction.enregistrer_catalogue(CATALOGUE_TEST)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(fonctionnalites, "delai", lambda _id: 100.0)  # délai très long
    passages = []

    async def faux_passage(contexte, hote): passages.append(1); return 1

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.construction, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_constructions(contexte))
        await asyncio.sleep(0.2)
        assert len(passages) == 1  # le premier passage a lieu tout de suite, puis 100 s d'attente
        fonctionnalites.forcer("constructions")
        await asyncio.sleep(0.2)
        assert len(passages) == 2 and not fonctionnalites.forcage_demande("constructions")  # forcé, une seule fois
        await asyncio.sleep(0.2)
        assert len(passages) == 2
        e._contexte = None
        await tache

    asyncio.run(scenario())
    fonctionnalites.reinitialiser_suivi()


def test_un_passage_force_respecte_l_interrupteur(client, monkeypatch):
    from bogam import ecran as module, expeditions, fonctionnalites

    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(expeditions, "a_lancer", lambda: True)
    passages = []

    async def faux_passage(contexte, hote): passages.append(1); return 0

    monkeypatch.setattr(module.expeditions, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"
        fonctionnalites.forcer("expeditions")  # expéditions éteintes (par défaut)
        tache = asyncio.ensure_future(e._boucle_expeditions(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []
    fonctionnalites.reinitialiser_suivi()


def test_forcer_reveille_la_surveillance(client, monkeypatch):
    from bogam import ecran as module, fonctionnalites, reglages

    reglages.enregistrer("compte", {"alias": "P", "serveur": "Galileo"})
    fonctionnalites.reinitialiser_suivi()
    monkeypatch.setattr(fonctionnalites, "delai", lambda _id: 100.0)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu, verifs = contexte, "s288-fr.ogame.gameforge.com", []

        async def valide(hote): verifs.append(hote); return False

        e.session_jeu_perdue = valide
        tache = asyncio.ensure_future(e._boucle_surveillance(contexte))
        await asyncio.sleep(0.2)
        assert verifs == []  # le délai de 100 s court
        fonctionnalites.forcer("surveillance")
        await asyncio.sleep(1.3)
        assert verifs == ["s288-fr.ogame.gameforge.com"] and not fonctionnalites.forcage_demande("surveillance")
        e._contexte = None
        tache.cancel()

    asyncio.run(scenario())
    fonctionnalites.reinitialiser_suivi()


# --- Onglet « Journal » (GRAZI-84) -------------------------------------------------------------


def test_onglet_journal_dans_le_menu_et_vide_au_depart(client):
    c, _, _ = client
    page = c.get("/journal").text
    assert 'href="/journal"' in page and "Rien pour l'instant" in page
    assert 'href="/journal"' in c.get("/").text  # le lien est sur toutes les pages


def test_le_journal_montre_les_actions_du_bot_la_plus_recente_d_abord(client):
    from bogam import expeditions, journal, recherche

    c, _, dossier = client
    expeditions.noter("Planète A : expédition envoyée en position 16.")
    recherche.noter("Planète B : recherche lancée.")
    page = c.get("/journal").text
    assert "Planète A : expédition envoyée" in page and "Planète B : recherche lancée" in page
    assert page.index("Planète B") < page.index("Planète A")  # la plus récente d'abord
    assert {l["source"] for l in journal.lignes()} == {"Expéditions", "Recherche"}
    assert (dossier / "journal.json").exists()


def test_le_journal_se_filtre_par_fonctionnalite_et_ignore_une_source_inconnue(client):
    from bogam import expeditions, recherche

    c, _, _ = client
    expeditions.noter("ligne-expe")
    recherche.noter("ligne-rech")
    page = c.get("/journal?source=Expéditions").text
    assert "ligne-expe" in page and "ligne-rech" not in page
    toutes = c.get("/journal?source=n-importe-quoi").text
    assert "ligne-expe" in toutes and "ligne-rech" in toutes


def test_le_journal_survit_a_un_redemarrage_et_est_limite(client):
    from bogam import journal

    _, _, dossier = client
    for i in range(journal.MAX + 20):
        journal.ajouter("Bot", f"ligne {i}")
    assert len(journal.lignes()) == journal.MAX and journal.lignes()[0]["texte"] == f"ligne {journal.MAX + 19}"
    journal._lignes = None  # comme après un redémarrage : on relit le fichier
    assert len(journal.lignes()) == journal.MAX and journal.lignes()[0]["texte"] == f"ligne {journal.MAX + 19}"
    (dossier / "journal.json").write_text("pas du json", encoding="utf-8")
    journal._lignes = None
    assert journal.lignes() == []  # un fichier abîmé ne fait pas tomber Bogam


def test_le_journal_est_pagine_et_signale_les_echecs(client):
    from bogam import journal

    c, _, _ = client
    for i in range(120):
        journal.ajouter("Bot", f"ligne {i}")
    journal.ajouter("Import / export", "Passage terminé : échec (TimeoutError), nouvel essai plus tard.")
    journal.ajouter("Surveillance de la session", "Session de jeu perdue : relance automatique.")
    p1 = c.get("/journal").text
    assert "Page 1 sur 3" in p1 and "page=2" in p1 and p1.count('<tr class="') == 50
    assert 'class="etiquette echec">Échec' in p1 and 'class="etiquette alerte">Alerte' in p1  # texte + couleur, pas la couleur seule
    assert 'class="badge-source c' in p1 and "<thead>" in p1
    p3 = c.get("/journal?page=3").text
    assert "Page 3 sur 3" in p3 and p3.count('<tr class="') == 22
    assert "Page 3 sur 3" in c.get("/journal?page=99").text and "Page 1 sur 3" in c.get("/journal?page=-4").text  # page hors limites : ramenée
    filtre = c.get("/journal?source=Import / export&page=1").text
    assert "Page 1 sur 1" in filtre and "TimeoutError" in filtre and "ligne 5" not in filtre


def test_reglages_menu_compact_pour_mobile_et_cartes_banque_flotte(client):
    c, _, _ = client
    page = c.get("/reglages?section=banque_flotte").text
    assert 'id="choix-section"' in page and 'value="banque_flotte" selected' in page  # sélecteur compact des sections
    assert page.count('<option value="') >= 13
    for carte in ("bf-lunes", "bf-vaisseaux", "bf-vitesse", "bf-regroupement", "bf-depense", "bf-planning"):
        assert f'id="{carte}"' in page
    assert 'class="barre-actions seule"' in page and page.count("<details") >= 4  # enregistrement accessible, explications repliables
    assert page.index('class="entete-fonction"') < page.index('id="carte-fonction"')  # titre d'abord, pilotage en dessous


def test_ferrailleur_un_seul_panneau_visible_mais_toutes_les_planetes_dans_le_formulaire(client):
    from bogam import construction

    c, _, _ = client
    construction.enregistrer_catalogue([
        {"cp": "111", "nom": "A", "coord": "[1:1:1]", "batiments": []},
        {"cp": "222", "nom": "B", "coord": "[1:2:1]", "batiments": []},
    ])
    page = c.get("/reglages?section=ferrailleur").text
    assert 'id="choix-planete"' in page and page.count('class="panneau-planete"') == 2
    assert 'data-cp="111"' in page and 'data-cp="222" hidden' in page  # la première planète est affichée, les autres repliées
    assert 'name="garder-111-203"' in page and 'name="garder-222-203"' in page  # tous les champs restent envoyés à l'enregistrement


def test_le_journal_echappe_le_texte(client):
    from bogam import journal

    c, _, _ = client
    journal.ajouter("Bot", "<script>alert(1)</script>")
    page = c.get("/journal").text
    assert "<script>alert(1)</script>" not in page and "&lt;script&gt;" in page


def test_bouton_bot_et_passage_force_sont_notes_au_journal(client, monkeypatch):
    from bogam import construction, journal

    c, appli, _ = client
    c.post("/bot", data={"etat": "off"})
    c.post("/bot", data={"etat": "on"})
    textes = [l["texte"] for l in journal.lignes() if l["source"] == "Bot"]
    assert textes == ["Bot allumé (bouton du bandeau).", "Bot éteint (bouton du bandeau)."]
    construction.enregistrer_catalogue(CATALOGUE_TEST)
    construction.enregistrer_objectifs(True, {"niveau-111-1": "50"})
    _jeu_ouvert(appli, monkeypatch)
    c.post("/reglages/fonctionnalites/constructions/forcer")
    assert any(l["source"] == "Constructions" and "Passage forcé demandé" in l["texte"] for l in journal.lignes())
    from bogam import fonctionnalites
    fonctionnalites.reinitialiser_suivi()


def test_un_passage_termine_est_note_mais_pas_la_verification_de_routine(client):
    from bogam import fonctionnalites as f, journal

    f.noter_passage("expeditions", "2 expédition(s) envoyée(s)")
    f.noter_passage("surveillance", "session valide")
    f.noter_passage("surveillance", "session perdue : relance du serveur")
    textes = [(l["source"], l["texte"]) for l in journal.lignes()]
    assert ("Expéditions", "Passage terminé : 2 expédition(s) envoyée(s).") in textes
    assert ("Surveillance de la session", "Passage terminé : session perdue : relance du serveur.") in textes
    assert not any("session valide" in t for _, t in textes)
    f.reinitialiser_suivi()


# --- Import / export : payer l'offre du jour puis récupérer l'objet (GRAZI-87) -------------------------


def _lu_import_export(**remplace):
    """Ce que le script de lecture renvoie sur la vue Import / export (valeurs observées le 29/11/2026, rien acheté)."""
    lu = {
        "present": True, "prix": "51.261", "total": "0", "payer": True, "payer_actif": False, "planete": "2", "source": "planet",
        "maxi": {"metal": "236.832.035", "crystal": "50.430.763", "deuterium": "112.819.021"},
        "multiplicateurs": {"metal": 1, "crystal": 1.5, "deuterium": 3}, "a_prendre": False, "objet_paye": "",
    }
    lu.update(remplace)
    return lu


def test_import_export_nombre_et_quantite_necessaire(client):
    from bogam import import_export as ie

    assert ie.nombre("51.261") == 51261 and ie.nombre("1 234") == 1234 and ie.nombre("0") == 0
    assert ie.nombre("") is None and ie.nombre(None) is None and ie.nombre("abc") is None
    assert ie.quantite_necessaire(51261, 1) == 51261
    assert ie.quantite_necessaire(51261, 1.5) == 34174  # arrondi au-dessus : 34 173,99 ne suffirait pas
    assert ie.quantite_necessaire(51261, 3) == 17087


def test_import_export_decider(client):
    from bogam import import_export as ie

    assert ie.decider(_lu_import_export(), "2", "metal")[0] == "payer"
    assert ie.decider(_lu_import_export(), "2", "deuterium")[0] == "payer"
    assert ie.decider(None, "2", "metal")[0] == "rien" and ie.decider({"present": False}, "2", "metal")[0] == "rien"
    # objet déjà payé : on le récupère, sans repayer, même si la ressource manque
    deja = _lu_import_export(a_prendre=True, maxi={"metal": "0", "crystal": "0", "deuterium": "0"})
    assert ie.decider(deja, "2", "metal")[0] == "prendre"
    action, raison = ie.decider(_lu_import_export(planete="1"), "2", "metal")
    assert action == "rien" and "n'est pas celle du réglage" in raison
    assert ie.decider(_lu_import_export(source="moon"), "2", "metal")[0] == "rien"
    assert "aucune offre" in ie.decider(_lu_import_export(prix=None), "2", "metal")[1]
    assert "aucune offre" in ie.decider(_lu_import_export(payer=False), "2", "metal")[1]
    action, raison = ie.decider(_lu_import_export(maxi={"metal": "51.260", "crystal": "0", "deuterium": "0"}), "2", "metal")
    assert action == "rien" and "pas assez de métal" in raison and "51260 disponibles, 51261 nécessaires" in raison
    assert ie.decider(_lu_import_export(maxi={"metal": "1", "crystal": "34.173", "deuterium": "0"}), "2", "crystal")[0] == "rien"
    assert ie.decider(_lu_import_export(maxi={"metal": "1", "crystal": "34.174", "deuterium": "0"}), "2", "crystal")[0] == "payer"
    assert ie.decider(_lu_import_export(maxi={}), "2", "metal")[0] == "rien"  # quantité illisible


def test_import_export_paiement_pret_seulement_si_le_total_atteint_le_prix(client):
    from bogam import import_export as ie

    assert ie.paiement_pret(_lu_import_export(total="51.261", payer_actif=True))
    assert not ie.paiement_pret(_lu_import_export(total="51.261", payer_actif=False))  # « Payer » reste grisé
    assert not ie.paiement_pret(_lu_import_export(total="50.000", payer_actif=True))
    assert not ie.paiement_pret(None)


def test_import_export_message_et_nom_de_l_objet(client):
    from bogam import import_export as ie

    assert ie.message({"success": True, "message": "<b>Bien joué</b>  !"}) == "Bien joué !"
    assert ie.message({"success": False, "errors": [{"message": "Pas assez de ressources"}]}) == "Pas assez de ressources"
    assert ie.message(None) == "" and ie.message({"success": False}) == ""
    assert ie.nom_objet({"item": {"title": "<h3>Bronze</h3> <p>Boîte</p>"}}) == "Bronze Boîte"
    assert ie.nom_objet({"item": {"itemText": "Un objet"}}) == "Un objet" and ie.nom_objet({}) == ""


def test_import_export_reglages_planete_et_ressource_valeurs_invalides_refusees(client):
    from bogam import construction as c, import_export as ie, reglages

    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    assert ie.reglage() == {"planete": "", "ressource": ""} and not ie.a_lancer()
    ie.enregistrer({"planete": "1", "ressource": "crystal"})
    assert ie.reglage() == {"planete": "1", "ressource": "crystal"} and ie.a_lancer()
    ie.enregistrer({"planete": "1", "ressource": ""})
    assert not ie.a_lancer()  # il faut les deux
    for mauvais in ({"planete": "99", "ressource": "metal"}, {"planete": "1", "ressource": "or"}):
        with pytest.raises(reglages.ErreurReglages):
            ie.enregistrer(mauvais)
    assert ie.reglage() == {"planete": "1", "ressource": ""}  # rien n'a été écrit par les refus


def _preparer_import_export(monkeypatch, lu, apres=None, reponse_paiement=None, reponse_prise=None, ressource="metal"):
    from bogam import construction as c, import_export as ie

    ie.journal.clear(); ie._derniere_decision.clear()
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}, {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]"}])
    ie.enregistrer({"planete": "2", "ressource": ressource})
    contexte = _ContexteDecouverte()
    actions = []

    async def ouvrir(page, hote, cp): actions.append(("ouvrir", cp)); page.adresses.append(ie.adresse_import_export(hote, cp)); return lu

    async def attribuer(page, res): actions.append(("attribuer", res)); return apres if apres is not None else lu

    async def payer(page): actions.append(("payer",)); return reponse_paiement

    async def prendre(page): actions.append(("prendre",)); return reponse_prise

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(ie, "ouvrir_et_lire", ouvrir)
    monkeypatch.setattr(ie, "attribuer", attribuer)
    monkeypatch.setattr(ie, "payer", payer)
    monkeypatch.setattr(ie, "prendre", prendre)
    monkeypatch.setattr(ie.humain, "pause", sans_pause)
    return contexte, actions


def test_import_export_passage_attribue_paye_puis_recupere(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    contexte, actions = _preparer_import_export(
        monkeypatch, _lu_import_export(), apres=_lu_import_export(total="51.261", payer_actif=True),
        reponse_paiement={"success": True, "message": "Offre payée"}, reponse_prise={"success": True, "item": {"title": "Bronze"}})
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert actions == [("ouvrir", "2"), ("attribuer", "metal"), ("payer",), ("prendre",)]
    assert "component=trader&cp=2&action=importexport" in contexte.page.adresses[-1]
    assert any("objet récupéré : Bronze" in ligne for ligne in ie.journal) and any("offre payée avec du métal" in l for l in ie.journal)


def test_import_export_passage_n_utilise_que_la_ressource_choisie(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    contexte, actions = _preparer_import_export(
        monkeypatch, _lu_import_export(), apres=_lu_import_export(total="51.261", payer_actif=True),
        reponse_paiement={"success": True}, reponse_prise={"success": True}, ressource="deuterium")
    asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert ("attribuer", "deuterium") in actions and not any(a == ("attribuer", "metal") for a in actions)


def test_import_export_passage_ne_paie_pas_sans_assez_de_ressource_ou_sans_offre(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    pauvre = _lu_import_export(maxi={"metal": "100", "crystal": "0", "deuterium": "0"})
    contexte, actions = _preparer_import_export(monkeypatch, pauvre)
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert actions == [("ouvrir", "2")] and any("pas assez de métal" in l for l in ie.journal)
    asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert sum("pas assez de métal" in l for l in ie.journal) == 1  # la même raison n'est pas répétée
    contexte, actions = _preparer_import_export(monkeypatch, _lu_import_export(prix=None, payer=False))
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0 and actions == [("ouvrir", "2")]


def test_import_export_passage_ne_paie_pas_si_payer_reste_grise(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    contexte, actions = _preparer_import_export(monkeypatch, _lu_import_export(), apres=_lu_import_export(total="40.000", payer_actif=False))
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert actions == [("ouvrir", "2"), ("attribuer", "metal")]  # jamais de clic sur « Payer »


def test_import_export_passage_paiement_refuse_ne_recupere_rien(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    contexte, actions = _preparer_import_export(
        monkeypatch, _lu_import_export(), apres=_lu_import_export(total="51.261", payer_actif=True),
        reponse_paiement={"success": False, "errors": [{"message": "Offre expirée"}]})
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert actions[-1] == ("payer",) and any("Offre expirée" in l for l in ie.journal)


def test_import_export_passage_objet_deja_paye_est_recupere_sans_repayer(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    contexte, actions = _preparer_import_export(
        monkeypatch, _lu_import_export(a_prendre=True), reponse_prise={"success": True, "item": {"title": "Argent"}})
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert actions == [("ouvrir", "2"), ("prendre",)]


def test_import_export_passage_objet_paye_mais_non_recupere_est_signale(client, monkeypatch):
    import asyncio
    from bogam import import_export as ie

    contexte, actions = _preparer_import_export(
        monkeypatch, _lu_import_export(), apres=_lu_import_export(total="51.261", payer_actif=True),
        reponse_paiement={"success": True}, reponse_prise=None)
    assert asyncio.run(ie.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert actions[-1] == ("prendre",) and any("objet payé mais pas récupéré" in l for l in ie.journal)


def test_import_export_ne_clique_jamais_sur_echanger():
    """Garde-fou : le code n'a aucun chemin vers « Échanger » (500 d'antimatière) ni vers l'action d'échange du jeu."""
    from pathlib import Path

    source = (Path(__file__).resolve().parent.parent / "bogam" / "import_export.py").read_text(encoding="utf-8")
    clics = [l for l in source.splitlines() if "locator(" in l or "_envoyer(" in l]
    assert clics and not any("change" in l.lower() for l in clics)
    assert "importExportChange" not in source and "changeImportItem" not in source


def test_import_export_page_et_enregistrement_par_la_page(client):
    from bogam import construction as c, import_export as ie

    cl, _, _ = client
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    page = cl.get("/reglages?section=import_export")
    assert page.status_code == 200 and 'action="/reglages/import_export"' in page.text and "G2-98" in page.text
    assert 'name="ressource"' in page.text and "Forcer le passage" in page.text and "Import / export" in page.text
    ok = cl.post("/reglages/import_export", data={"planete": "1", "ressource": "deuterium"}, follow_redirects=False)
    assert ok.status_code == 303 and ie.reglage() == {"planete": "1", "ressource": "deuterium"}
    assert '<option value="deuterium" selected>' in cl.get("/reglages?section=import_export").text
    refus = cl.post("/reglages/import_export", data={"planete": "1", "ressource": "or"})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text
    assert ie.reglage()["ressource"] == "deuterium"


def test_import_export_interrupteur_delai_et_la_boucle(client, monkeypatch):
    import asyncio
    from bogam import construction as c, ecran as module, fonctionnalites, import_export

    f = fonctionnalites
    assert f.etat("import_export") == {"actif": False, "delai_min": 3600, "delai_max": 3600}  # éteinte par défaut
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    import_export.enregistrer({"planete": "1", "ressource": "metal"})
    f.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(f, "delai", lambda _id: 100.0)
    passages = []

    async def faux_passage(contexte, hote): passages.append(hote); return 1

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.import_export, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_import_export(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteinte
    f.enregistrer("import_export", {"actif": "1", "h_min": "1", "m_min": "0", "h_max": "1", "m_max": "0"})
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]
    assert f._suivi["import_export"]["resume"] == "1 objet(s) récupéré(s)"
    f.reinitialiser_suivi()


# --- Ferrailleur : ferrailler ce qui dépasse le nombre à garder (GRAZI-88) -----------------------------


def _lu_ferrailleur(**remplace):
    """Ce que le script de lecture renvoie sur la vue Ferrailleur (quantités observées le 29/11/2026 sur G2-98)."""
    lu = {
        "present": True, "planete": "2", "bouton_actif": False,
        "quantites": {"202": 5614, "203": 13084, "204": 7, "210": 1216, "218": 1, "219": 0},
        "saisies": {"202": 0, "203": 0, "204": 0, "210": 0, "218": 0, "219": 0},
    }
    lu.update(remplace)
    return lu


def test_ferrailleur_decider_ferraille_le_surplus_et_jamais_une_case_vide(client):
    from bogam import ferrailleur as fe

    plan, raison = fe.decider(_lu_ferrailleur(), "2", {"210": 1000, "204": 7})
    assert plan == {"210": 216} and "216 sonde d'espionnage" in raison  # 204 : exactement le nombre à garder
    plan, _ = fe.decider(_lu_ferrailleur(), "2", {"202": 0})
    assert plan == {"202": 5614}  # 0 à garder = tout ferrailler
    plan, _ = fe.decider(_lu_ferrailleur(), "2", {"210": 1216 + 5, "204": 100, "219": 0})
    assert plan == {}  # moins que le nombre à garder : jamais de négatif
    # case vide : Grand transporteur, Faucheur... ne sont jamais dans le plan, même s'il y en a des milliers
    plan, _ = fe.decider(_lu_ferrailleur(), "2", {"210": 0})
    assert plan == {"210": 1216} and "203" not in plan and "218" not in plan


def test_ferrailleur_decider_refuse_une_page_illisible_ou_d_une_autre_planete(client):
    from bogam import ferrailleur as fe

    assert fe.decider(None, "2", {"210": 0})[0] == {} and fe.decider({"present": False}, "2", {"210": 0})[0] == {}
    plan, raison = fe.decider(_lu_ferrailleur(planete="1"), "2", {"210": 0})
    assert plan == {} and "n'est pas celle du réglage" in raison
    assert fe.decider(_lu_ferrailleur(quantites={"210": None}), "2", {"210": 0})[0] == {}  # quantité illisible


def test_ferrailleur_saisie_conforme_seulement_si_le_jeu_a_pris_les_nombres_du_plan(client):
    from bogam import ferrailleur as fe

    ok = _lu_ferrailleur(bouton_actif=True, saisies={"210": 216, "202": 0})
    assert fe.saisie_conforme(ok, {"210": 216})
    assert not fe.saisie_conforme(_lu_ferrailleur(bouton_actif=False, saisies={"210": 216}), {"210": 216})  # bouton grisé
    assert not fe.saisie_conforme(_lu_ferrailleur(bouton_actif=True, saisies={"210": 215}), {"210": 216})
    assert not fe.saisie_conforme(_lu_ferrailleur(bouton_actif=True, saisies={"210": 216, "203": 5}), {"210": 216})  # un type en trop
    assert not fe.saisie_conforme(None, {"210": 1})


def test_ferrailleur_reste_conforme_repere_un_type_ferraille_en_trop(client):
    from bogam import ferrailleur as fe

    reponse = {"allTechnologies": {"210": {"amount": 1000}, "204": {"amount": 7}}}
    assert fe.reste_conforme(reponse, {"210": 1000, "204": 7}) == []
    assert fe.reste_conforme(reponse, {"210": 1001}) == ["Sonde d'espionnage"]
    assert fe.reste_conforme({}, {"210": 5}) == [] and fe.reste_conforme(None, {"210": 5}) == []  # rien de lisible : pas de faux positif


def test_ferrailleur_reglages_valeurs_invalides_refusees_et_case_vide_ignoree(client):
    import pytest
    from bogam import construction as c, ferrailleur as fe, reglages

    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}, {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]"}])
    assert fe.reglage() == {"garder": {}} and not fe.a_lancer()
    fe.enregistrer({"garder-1-210": "1 000", "garder-1-204": "0", "garder-1-203": "", "garder-2-202": "12"})
    assert fe.reglage() == {"garder": {"1": {"204": 0, "210": 1000}, "2": {"202": 12}}} and fe.a_lancer()
    for mauvais in ({"garder-1-210": "-1"}, {"garder-1-210": "abc"}, {"garder-1-210": "1.5x"}, {"garder-1-210": "9999999999"}):
        with pytest.raises(reglages.ErreurReglages):
            fe.enregistrer(mauvais)
    assert fe.reglage()["garder"]["1"]["210"] == 1000  # rien n'a été écrit par les refus
    assert fe.valeurs_formulaire()["1"]["210"] == "1000" and fe.valeurs_formulaire()["2"]["210"] == ""
    fe.enregistrer({})
    assert fe.reglage() == {"garder": {}} and not fe.a_lancer()


def _preparer_ferrailleur(monkeypatch, lu, apres=None, reponse=None, regles=None):
    from bogam import construction as c, ferrailleur as fe

    fe.journal.clear(); fe._derniere_decision.clear(); fe.lever_suspension()
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}, {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]"}])
    fe.enregistrer(regles if regles is not None else {"garder-2-210": "1000"})
    contexte = _ContexteDecouverte()
    actions = []

    async def ouvrir(page, hote, cp): actions.append(("ouvrir", cp)); page.adresses.append(fe.adresse_ferrailleur(hote, cp)); return lu

    async def saisir(page, plan): actions.append(("saisir", dict(plan))); return apres if apres is not None else lu

    async def valider(page): actions.append(("valider",)); return reponse

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(fe, "ouvrir_et_lire", ouvrir)
    monkeypatch.setattr(fe, "saisir", saisir)
    monkeypatch.setattr(fe, "valider", valider)
    monkeypatch.setattr(fe.humain, "pause", sans_pause)
    return contexte, actions


def test_ferrailleur_passage_saisit_le_surplus_puis_valide(client, monkeypatch):
    import asyncio
    from bogam import ferrailleur as fe

    contexte, actions = _preparer_ferrailleur(
        monkeypatch, _lu_ferrailleur(), apres=_lu_ferrailleur(bouton_actif=True, saisies={"210": 216}),
        reponse={"error": False, "success": True, "message": "Merci", "allTechnologies": {"210": {"amount": 1000}}})
    assert asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com")) == 216
    assert actions == [("ouvrir", "2"), ("saisir", {"210": 216}), ("valider",)]  # la planète 1 n'a aucun réglage : jamais ouverte
    assert contexte.page.adresses[-1].endswith("component=trader&cp=2&action=scrap")
    assert any("216 vaisseau(x) ferraillé(s)" in l and "sonde d'espionnage" in l for l in fe.journal) and not fe.suspension["raison"]


def test_ferrailleur_passage_ne_fait_rien_s_il_n_y_a_pas_de_surplus(client, monkeypatch):
    import asyncio
    from bogam import ferrailleur as fe

    contexte, actions = _preparer_ferrailleur(monkeypatch, _lu_ferrailleur(), regles={"garder-2-210": "1216", "garder-2-202": "6000"})
    assert asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert actions == [("ouvrir", "2")] and any("rien à ferrailler" in l for l in fe.journal)
    asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert sum("rien à ferrailler" in l for l in fe.journal) == 1  # la même raison n'est pas répétée


def test_ferrailleur_passage_ne_valide_pas_si_la_saisie_n_est_pas_conforme(client, monkeypatch):
    import asyncio
    from bogam import ferrailleur as fe

    contexte, actions = _preparer_ferrailleur(monkeypatch, _lu_ferrailleur(), apres=_lu_ferrailleur(bouton_actif=False))
    assert asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert [a[0] for a in actions] == ["ouvrir", "saisir"] and any("rien n'est ferraillé" in l for l in fe.journal)  # jamais de clic final
    contexte, actions = _preparer_ferrailleur(
        monkeypatch, _lu_ferrailleur(), apres=_lu_ferrailleur(bouton_actif=True, saisies={"210": 216, "203": 3}))
    assert asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0 and ("valider",) not in actions


def test_ferrailleur_passage_refus_du_jeu_ne_compte_rien(client, monkeypatch):
    import asyncio
    from bogam import ferrailleur as fe

    contexte, actions = _preparer_ferrailleur(
        monkeypatch, _lu_ferrailleur(), apres=_lu_ferrailleur(bouton_actif=True, saisies={"210": 216}),
        reponse={"error": True, "message": "Trop de vaisseaux"})
    assert asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert actions[-1] == ("valider",) and any("Trop de vaisseaux" in l for l in fe.journal) and not fe.suspension["raison"]
    contexte, actions = _preparer_ferrailleur(
        monkeypatch, _lu_ferrailleur(), apres=_lu_ferrailleur(bouton_actif=True, saisies={"210": 216}), reponse=None)
    assert asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0 and any("pas de réponse exploitable" in l for l in fe.journal)


def test_ferrailleur_passage_se_suspend_si_le_jeu_a_ferraille_trop(client, monkeypatch):
    import asyncio
    from bogam import ferrailleur as fe

    contexte, _ = _preparer_ferrailleur(
        monkeypatch, _lu_ferrailleur(), apres=_lu_ferrailleur(bouton_actif=True, saisies={"210": 216}),
        reponse={"error": False, "success": True, "allTechnologies": {"210": {"amount": 900}}})
    asyncio.run(fe.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert fe.suspension["raison"] and "Sonde d'espionnage" in fe.suspension["raison"] and not fe.a_lancer()
    fe.enregistrer({"garder-2-210": "1000"})  # enregistrer de nouveau lève la suspension
    assert not fe.suspension["raison"] and fe.a_lancer()


def test_ferrailleur_ne_touche_pas_aux_defenses_et_ne_clique_que_sur_les_bons_elements():
    """Garde-fou : le code ne vise que les champs de vaisseaux, le bouton « Mettre à la ferraille » et le « Oui » de la confirmation."""
    from pathlib import Path

    source = (Path(__file__).resolve().parent.parent / "bogam" / "ferrailleur.py").read_text(encoding="utf-8")
    clics = [l.strip() for l in source.splitlines() if "locator(" in l]
    assert clics and all(("#ship_" in l) or ("#js_scrapScrapIT" in l) or ("#errorBoxDecision .yes" in l) for l in clics)
    assert "scrap_defense" not in source and "js_scrapBargain" not in source  # ni défenses ni « Négocier » (antimatière)


def test_ferrailleur_page_et_enregistrement_par_la_page(client):
    from bogam import construction as c, ferrailleur as fe

    cl, _, _ = client
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    page = cl.get("/reglages?section=ferrailleur")
    assert page.status_code == 200 and 'action="/reglages/ferrailleur"' in page.text and "G2-98" in page.text
    assert 'name="garder-1-210"' in page.text and "Forcer le passage" in page.text and "Ferrailleur" in page.text
    ok = cl.post("/reglages/ferrailleur", data={"garder-1-210": "1000", "garder-1-203": ""}, follow_redirects=False)
    assert ok.status_code == 303 and fe.reglage() == {"garder": {"1": {"210": 1000}}}
    assert 'name="garder-1-210" type="text" inputmode="numeric" autocomplete="off" value="1000"' in cl.get("/reglages?section=ferrailleur").text
    refus = cl.post("/reglages/ferrailleur", data={"garder-1-210": "beaucoup"})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text and fe.reglage()["garder"]["1"]["210"] == 1000


def test_ferrailleur_interrupteur_delai_et_la_boucle(client, monkeypatch):
    import asyncio
    from bogam import construction as c, ecran as module, ferrailleur, fonctionnalites

    f = fonctionnalites
    assert f.etat("ferrailleur") == {"actif": False, "delai_min": 3600, "delai_max": 3600}  # éteinte par défaut
    c.enregistrer_catalogue([{"cp": "1", "nom": "G2-98", "coord": "[2:98:15]"}])
    ferrailleur.enregistrer({"garder-1-210": "1000"})
    f.reinitialiser_suivi()
    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(f, "delai", lambda _id: 100.0)
    passages = []

    async def faux_passage(contexte, hote): passages.append(hote); return 3

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.ferrailleur, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_ferrailleur(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    asyncio.run(scenario())
    assert passages == []  # éteinte
    f.enregistrer("ferrailleur", {"actif": "1", "h_min": "1", "m_min": "0", "h_max": "1", "m_max": "0"})
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]
    assert f._suivi["ferrailleur"]["resume"] == "3 vaisseau(x) ferraillé(s)"
    f.reinitialiser_suivi()


# --- Banque flotte : renvoyer la flotte de lune en lune (GRAZI-90) --------------------------------------

CATALOGUE_LUNES = [
    {"cp": "1", "nom": "G2-98", "coord": "[2:98:15]", "lune": "11"},
    {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]", "lune": "12"},
    {"cp": "3", "nom": "G3-93", "coord": "[3:93:15]", "lune": ""},  # pas de lune
    {"cp": "4", "nom": "G3-190", "coord": "[3:190:15]", "lune": "14"},
]


def _lu_banque(**remplace):
    """Ce que le script de lecture renvoie sur la page Flotte d'une lune (structure observée le 29/11/2026)."""
    lu = {
        "cp": "11", "planete": {"galaxy": 2, "system": 98, "position": 15, "type": 3, "name": "Lune"},
        "flottes": 14, "maxFlottes": 26, "vacances": False,
        "navires": {"202": 767990, "203": 1406088, "210": 73262, "219": 0},
    }
    lu.update(remplace)
    return lu


def test_banque_lecture_des_planetes_repere_la_lune():
    from bogam import construction

    assert "a.moonlink" in construction._SCRIPT_PLANETES and "lune:" in construction._SCRIPT_PLANETES


def test_banque_decider_envoie_tous_les_vaisseaux_des_types_coches(client):
    from bogam import banque_flotte as bf

    plan, raison = bf.decider(_lu_banque(), "11", ["202", "203", "219"])
    assert plan == {"202": 767990, "203": 1406088} and "arrivée" in raison  # la sonde (210) n'est pas cochée : elle reste ; 219 : aucun
    assert bf.decider(_lu_banque(), "11", ["219"])[0] == {} and "pas là" in bf.decider(_lu_banque(), "11", ["219"])[1]


def test_banque_decider_refuse_une_page_illisible_une_planete_ou_des_slots_pleins(client):
    from bogam import banque_flotte as bf

    assert bf.decider(None, "11", ["202"])[0] == {}
    assert bf.decider(_lu_banque(cp="12"), "11", ["202"])[0] == {}  # page d'une autre lune
    planete = {"galaxy": 2, "system": 98, "position": 15, "type": 1, "name": "G2-98"}
    plan, raison = bf.decider(_lu_banque(planete=planete), "11", ["202"])
    assert plan == {} and "pas une lune" in raison  # jamais depuis une planète
    assert bf.decider(_lu_banque(vacances=True), "11", ["202"])[0] == {}
    plan, raison = bf.decider(_lu_banque(flottes=26), "11", ["202"])
    assert plan == {} and "slots de flotte" in raison
    assert bf.decider(_lu_banque(flottes=None), "11", ["202"])[0] == {}


def test_banque_destination_est_une_autre_lune_au_hasard_sans_revenir_en_arriere():
    from bogam import banque_flotte as bf

    lunes = [{"cp": "11", "nom": "a", "coord": "[2:98:15]"}, {"cp": "12", "nom": "b", "coord": "[2:179:15]"}, {"cp": "14", "nom": "c", "coord": "[3:190:15]"}]
    for _ in range(200):  # jamais la lune où la flotte se trouve
        assert bf.choisir_destination(lunes, "11")["cp"] in {"12", "14"}
    for _ in range(200):  # et pas celle d'où elle vient, quand il y a le choix
        assert bf.choisir_destination(lunes, "11", venue_de="12")["cp"] == "14"
    assert {bf.choisir_destination(lunes, "11")["cp"] for _ in range(200)} == {"12", "14"}  # le trajet varie vraiment
    assert bf.choisir_destination(lunes[:2], "11", venue_de="12")["cp"] == "12"  # deux lunes seulement : retour obligatoire
    assert bf.choisir_destination(lunes[:1], "11") is None and bf.choisir_destination(lunes, "99") is None
    assert bf.coordonnees("[3:190:15]") == (3, 190, 15) and bf.coordonnees("n'importe quoi") is None


def test_banque_vitesse_tiree_entre_le_minimum_et_le_maximum():
    from bogam import banque_flotte as bf

    assert {bf.choisir_vitesse(3, 5) for _ in range(300)} == {3, 4, 5}
    assert bf.choisir_vitesse(10, 10) == 10 and {bf.choisir_vitesse(1, 10) for _ in range(500)} == set(range(1, 11))


def test_banque_envoi_conforme_exige_une_lune_la_mission_stationner_et_le_bouton():
    from bogam import banque_flotte as bf

    lu = {"navires": {"202": 5}, "cible": {"galaxy": 3, "system": 190, "position": 15, "type": 3}, "mission": 4, "vitesse": 4, "envoi_possible": True}
    assert bf.envoi_conforme(lu, {"202": 5}, (3, 190, 15)) == "" and bf.envoi_conforme(lu, {"202": 5}, (3, 190, 15), 4) == ""
    assert "70 %" in bf.envoi_conforme(lu, {"202": 5}, (3, 190, 15), 7)  # le jeu a gardé 40 % : refusé
    assert "pas une lune" in bf.envoi_conforme({**lu, "cible": {**lu["cible"], "type": 1}}, {"202": 5}, (3, 190, 15))  # planète : refusé
    assert "inattendue" in bf.envoi_conforme(lu, {"202": 5}, (3, 190, 14))
    assert "vaisseaux" in bf.envoi_conforme({**lu, "navires": {"202": 4}}, {"202": 5}, (3, 190, 15))
    assert "Stationner" in bf.envoi_conforme({**lu, "mission": 3}, {"202": 5}, (3, 190, 15))
    assert "actif" in bf.envoi_conforme({**lu, "envoi_possible": False}, {"202": 5}, (3, 190, 15))
    assert bf.envoi_conforme(None, {"202": 5}, (3, 190, 15)) != ""


def test_banque_envoi_constate():
    from bogam import banque_flotte as bf

    avant = _lu_banque()
    assert bf.envoi_constate(avant, _lu_banque(navires={"202": 0, "203": 0}), {"202": 767990, "203": 1406088})
    assert bf.envoi_constate(avant, _lu_banque(flottes=15), {"202": 767990})  # les vaisseaux ne sont pas relus mais un slot de plus est pris
    assert not bf.envoi_constate(avant, _lu_banque(), {"202": 767990}) and not bf.envoi_constate(avant, None, {"202": 1})


def test_banque_reglages_validation_et_ordre(client):
    from bogam import banque_flotte as bf, construction as c, reglages

    c.enregistrer_catalogue(CATALOGUE_LUNES)
    assert [m["cp"] for m in bf.lunes_connues()] == ["11", "12", "14"]  # la planète sans lune n'a pas de lune
    assert bf.reglage() == {"lunes": [], "vaisseaux": [], "hors_planning": False, "vitesse_min": 1, "vitesse_max": 10, "duree_min": None, "duree_max": None,
                             "regroupement": {"actif": False, "seuil": 10, "reste": 1, "ecart": 10, "quai_max": 60},
                             "depense": {"actif": False, "attente_max": 30, "marges": {}}} and not bf.a_lancer()
    for mauvais in (["11"], ["11", "99"]):
        with pytest.raises(reglages.ErreurReglages):
            bf.enregistrer(mauvais, ["202"], False)
    with pytest.raises(reglages.ErreurReglages):
        bf.enregistrer(["11", "12"], [], False)  # aucun type de vaisseau
    with pytest.raises(reglages.ErreurReglages):
        bf.enregistrer(["11", "12"], ["999"], False)
    assert bf.reglage()["lunes"] == []  # rien n'a été écrit
    for mauvaise in ((0, 5), (3, 11), (6, 3), (None, 4)):
        with pytest.raises(reglages.ErreurReglages):
            bf.enregistrer(["11", "12"], ["202"], False, *mauvaise)  # vitesse hors de 10-100 % ou minimum > maximum
    bf.enregistrer(["14", "11"], ["203", "202"], True, 2, 8)
    assert bf.reglage() == {"lunes": ["11", "14"], "vaisseaux": ["202", "203"], "hors_planning": True, "vitesse_min": 2, "vitesse_max": 8, "duree_min": None, "duree_max": None,
                             "regroupement": bf.REGROUPEMENT_DEFAUT, "depense": {"actif": False, "attente_max": 30, "marges": {}}} and bf.a_lancer()
    bf.enregistrer([], [], False)  # tout décocher est permis
    assert bf.reglage() == {"lunes": [], "vaisseaux": [], "hors_planning": False, "vitesse_min": 1, "vitesse_max": 10, "duree_min": None, "duree_max": None,
                             "regroupement": bf.REGROUPEMENT_DEFAUT, "depense": {"actif": False, "attente_max": 30, "marges": {}}}


class _PageBanque(_PageDecouverte):
    pass


def _preparer_banque(monkeypatch, etats, apres=None, refus=None, sans_duree=()):
    """`etats` : {cp de la lune: lecture de sa page Flotte} ; `apres` : lecture faite après l'envoi (par lune)."""
    from bogam import banque_flotte as bf, construction as c

    bf.journal.clear(); bf._derniere_decision.clear(); bf.lever_suspension()
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False)
    contexte = _ContexteDecouverte()
    actions, envoyees = [], set()

    async def lire(page):
        cp = page.adresses[-1].split("cp=")[-1]
        actions.append(("lire", cp))
        return (apres or {}).get(cp, etats[cp]) if cp in envoyees else etats[cp]

    async def envoyer(page, plan, coord, vitesse=None, contrainte=None):
        cp = page.adresses[-1].split("cp=")[-1]
        if refus:
            raise bf.EnvoiRefuse(refus)
        if contrainte and coord in sans_duree:  # le jeu n'a aucun pas de vitesse dans l'intervalle pour cette destination
            actions.append(("sans_duree", cp, coord))
            raise bf.AucuneDuree("aucune vitesse")
        actions.append(("envoyer", cp, dict(plan), coord, vitesse, contrainte))
        envoyees.add(cp)
        duree = (contrainte["min"] + contrainte["max"]) // 2 if contrainte else 7200
        return {"chargement": {"metal": 31750798001, "crystal": 1636578078, "deuterium": 18078647231}, "vitesse": vitesse or 4, "duree": duree}

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(bf, "lire_etat", lire)
    monkeypatch.setattr(bf, "envoyer", envoyer)
    monkeypatch.setattr(bf.humain, "pause", sans_pause)
    return contexte, actions


def test_banque_passage_renvoie_la_flotte_vers_une_autre_lune_a_une_vitesse_reglee(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    vide = _lu_banque(cp="12", navires={"202": 0, "203": 0})
    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(), "12": vide, "14": _lu_banque(cp="14", navires={"202": 0})},
        apres={"11": _lu_banque(navires={"202": 0, "203": 0})})
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 3, 3)  # vitesse fixée à 30 %
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    envois = [a for a in actions if a[0] == "envoyer"]
    assert len(envois) == 1 and envois[0][:3] == ("envoyer", "11", {"202": 767990, "203": 1406088})
    assert envois[0][3] in {(2, 179, 15), (3, 190, 15)} and envois[0][4] == 3  # une autre lune (jamais une planète, jamais la sienne)
    assert any("flotte renvoyée vers" in l and "à 30 % de vitesse" in l and "métal 31 750 798 001" in l for l in bf.journal)
    assert not bf.suspension["raison"]
    assert any(a.endswith("component=fleetdispatch&cp=11") for a in contexte.page.adresses)


def test_banque_passage_ne_revient_pas_sur_la_lune_d_ou_elle_vient(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    lu14 = _lu_banque(cp="14", navires={"202": 10, "203": 20})
    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(navires={"202": 0}), "12": _lu_banque(cp="12", navires={"202": 0}), "14": lu14},
        apres={"14": _lu_banque(cp="14", navires={"202": 0, "203": 0})})
    bf._venue_de["14"] = "11"  # la flotte vient d'être envoyée de la lune 11 vers la lune 14
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert [a[:4] for a in actions if a[0] == "envoyer"] == [("envoyer", "14", {"202": 10, "203": 20}, (2, 179, 15))]  # vers 12, pas 11
    assert bf._venue_de["12"] == "14"  # on se souvient d'où elle vient pour le prochain tour


def test_banque_plusieurs_flottes_chacune_repart_de_sa_lune(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(navires={"202": 100}), "12": _lu_banque(cp="12", navires={"203": 50}), "14": _lu_banque(cp="14", navires={"202": 0})},
        apres={"11": _lu_banque(navires={"202": 0}), "12": _lu_banque(cp="12", navires={"203": 0})})
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 2
    assert [(a[1], a[2]) for a in actions if a[0] == "envoyer"] == [("11", {"202": 100}), ("12", {"203": 50})]


def test_banque_passage_ne_fait_rien_si_la_flotte_n_est_pas_arrivee(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    rien = lambda cp: _lu_banque(cp=cp, navires={"202": 0, "203": 0, "210": 500})  # des sondes non cochées ne déclenchent rien
    contexte, actions = _preparer_banque(monkeypatch, {"11": rien("11"), "12": rien("12"), "14": rien("14")})
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert not [a for a in actions if a[0] == "envoyer"] and not bf.suspension["raison"]


def test_banque_passage_refus_de_verification_n_envoie_rien_et_ne_suspend_pas(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
        refus="la mission Stationner n'est pas proposée par le jeu pour cette destination")
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert any("rien n'est envoyé" in l and "Stationner" in l for l in bf.journal) and not bf.suspension["raison"]
    asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert sum("rien n'est envoyé" in l for l in bf.journal) == 1  # la même ligne n'est pas répétée


def test_banque_passage_se_suspend_si_les_vaisseaux_sont_encore_la(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    contexte, _ = _preparer_banque(
        monkeypatch, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})})
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0  # relu : rien n'a changé
    assert "encore sur la lune" in bf.suspension["raison"] and not bf.a_lancer()
    bf.enregistrer(["11", "12", "14"], ["202"], False)  # enregistrer de nouveau lève la suspension
    assert not bf.suspension["raison"]


def test_banque_ne_clique_que_sur_les_bons_elements_et_cible_une_lune():
    from pathlib import Path
    from bogam import banque_flotte as bf

    source = (Path(__file__).resolve().parent.parent / "bogam" / "banque_flotte.py").read_text(encoding="utf-8")
    assert bf.MISSION == 4 and bf.TYPE_LUNE == 3
    assert "#pbutton" not in source.split('"""', 2)[2] and "#dbutton" not in source.split('"""', 2)[2]  # ni planète ni champ de débris
    assert "#mbutton" in source and "#sendFleet" in source and "#missionButton" in source


def test_banque_page_et_enregistrement_par_la_page(client):
    from bogam import banque_flotte as bf, construction as c

    cl, _, _ = client
    page = cl.get("/reglages?section=banque_flotte")
    assert page.status_code == 200 and "Aucune lune connue" in page.text and "Banque flotte" in page.text
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    page = cl.get("/reglages?section=banque_flotte")
    assert 'action="/reglages/banque_flotte"' in page.text and 'name="lune" value="11"' in page.text and 'name="navire" value="203"' in page.text
    assert 'name="hors_planning"' in page.text and "Forcer le passage" in page.text and "Lune de Colonie" in page.text
    assert 'name="vitesse_min"' in page.text and 'name="vitesse_max"' in page.text and "tirée au hasard" in page.text
    ok = cl.post("/reglages/banque_flotte", data={"lune": ["11", "14"], "navire": ["203", "202"], "hors_planning": "1", "vitesse_min": "30", "vitesse_max": "80"},
                 follow_redirects=False)
    assert ok.status_code == 303 and bf.reglage() == {"lunes": ["11", "14"], "vaisseaux": ["202", "203"], "hors_planning": True, "vitesse_min": 3, "vitesse_max": 8, "duree_min": None, "duree_max": None,
                                                                                                       "regroupement": bf.REGROUPEMENT_DEFAUT, "depense": {"actif": False, "attente_max": 30, "marges": {"1": 10, "2": 10, "4": 10}}}
    assert '<option value="30" selected>' in cl.get("/reglages?section=banque_flotte").text
    cochee = cl.get("/reglages?section=banque_flotte").text
    assert 'name="lune" value="11" checked' in cochee and 'name="hors_planning" value="1" checked' in cochee
    refus = cl.post("/reglages/banque_flotte", data={"lune": ["11"], "navire": ["202"]})
    assert refus.status_code == 400 and "Rien n'a été enregistré" in refus.text and "au moins deux lunes" in refus.text
    for mauvaise in ({"vitesse_min": "80", "vitesse_max": "30"}, {"vitesse_min": "35", "vitesse_max": "80"}, {"vitesse_min": "abc", "vitesse_max": "80"}):
        refus = cl.post("/reglages/banque_flotte", data={"lune": ["11", "14"], "navire": ["202"], **mauvaise})
        assert refus.status_code == 400 and "vitesse" in refus.text.lower() and "Rien n'a été enregistré" in refus.text
    assert bf.reglage()["lunes"] == ["11", "14"] and bf.reglage()["vitesse_min"] == 3


def test_banque_planning_hors_plage_seulement_si_le_reglage_le_permet(client):
    from datetime import datetime
    from zoneinfo import ZoneInfo
    from bogam import banque_flotte as bf, construction as c, fonctionnalites as f, planning

    c.enregistrer_catalogue(CATALOGUE_LUNES)
    planning.enregistrer(True, {})  # planning utilisé, aucune plage : le bot est en pause toute la semaine
    maintenant = datetime(2026, 11, 29, 12, 0, tzinfo=ZoneInfo("Europe/Paris"))
    assert not planning.en_marche(maintenant) and not planning.autorise(False, maintenant)
    assert planning.autorise(True, maintenant)  # hors planning accepté : seul le bouton On/Off compte
    assert planning.raison_pause(True) == "" and planning.raison_pause(False) == "hors des plages du planning"
    bf.enregistrer(["11", "12"], ["202"], False)
    assert not f.hors_planning("banque_flotte") and not f.hors_planning("ferrailleur")
    bf.enregistrer(["11", "12"], ["202"], True)
    assert f.hors_planning("banque_flotte") and not f.hors_planning("ferrailleur")  # le réglage ne concerne que la banque
    f.enregistrer("banque_flotte", {"actif": "1", "h_min": "0", "m_min": "5", "h_max": "0", "m_max": "5"})
    assert "en pause" not in f.texte_suivi("banque_flotte")
    planning.regler_allume(False)  # le bouton On/Off arrête toujours la banque
    assert not planning.autorise(True, maintenant) and "bot éteint" in planning.raison_pause(True)
    assert "en pause (bot éteint" in f.texte_suivi("banque_flotte")
    f.reinitialiser_suivi()


def _boucle_banque(monkeypatch, module):
    import asyncio
    from bogam import fonctionnalites as f

    monkeypatch.setattr(module, "VEILLE_CONSTRUCTION", 0.01)
    monkeypatch.setattr(f, "delai", lambda _id: 100.0)
    passages = []

    async def faux_passage(contexte, hote): passages.append(hote); return 2

    class Secondaire:
        async def close(self): pass

    monkeypatch.setattr(module.banque_flotte, "passage", faux_passage)

    async def scenario():
        e = module.Ecran()
        contexte = object()
        e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"

        async def secondaire(): return Secondaire()

        e._contexte_jeu = secondaire
        tache = asyncio.ensure_future(e._boucle_banque_flotte(contexte))
        await asyncio.sleep(0.2)
        e._contexte = None
        await tache

    return passages, scenario


def test_banque_interrupteur_delai_et_la_boucle_hors_planning(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, construction as c, ecran as module, fonctionnalites as f, planning

    assert f.etat("banque_flotte") == {"actif": False, "delai_min": 300, "delai_max": 300}  # éteinte par défaut
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    bf.enregistrer(["11", "12"], ["202"], False)
    f.reinitialiser_suivi()
    passages, scenario = _boucle_banque(monkeypatch, module)
    asyncio.run(scenario())
    assert passages == []  # éteinte
    f.enregistrer("banque_flotte", {"actif": "1", "h_min": "0", "m_min": "5", "h_max": "0", "m_max": "5"})
    planning.enregistrer(True, {})  # planning utilisé sans plage : pause
    asyncio.run(scenario())
    assert passages == []  # « hors planning » décoché : elle suit le planning
    f.reinitialiser_suivi()
    bf.enregistrer(["11", "12"], ["202"], True)
    asyncio.run(scenario())
    assert passages == ["s288-fr.ogame.gameforge.com"]  # « hors planning » coché : elle passe malgré la pause
    assert f._suivi["banque_flotte"]["resume"] == "2 flotte(s) renvoyée(s)"
    f.reinitialiser_suivi()
    passages.clear()
    planning.regler_allume(False)
    asyncio.run(scenario())
    assert passages == []  # le bouton On/Off arrête toujours la banque
    f.reinitialiser_suivi()


class _LocateurBanque:
    def __init__(self, page, selecteur): self.page, self.selecteur = page, selecteur
    async def count(self): return 1
    async def click(self, **_): self.page.actions.append(("clic", self.selecteur))
    async def wait_for(self, **_): pass
    async def press(self, *_, **__): pass
    async def press_sequentially(self, *_, **__): pass


class _PageEnvoiBanque:
    """Fausse page de l'étape 2 : enregistre l'ordre des gestes ; `vitesse_retenue` : False = le jeu ignore le clic sur la vitesse."""

    def __init__(self, vitesse_retenue=True):
        self.actions, self.vitesse_retenue = [], vitesse_retenue

    def locator(self, selecteur): return _LocateurBanque(self, selecteur)
    async def wait_for_timeout(self, *_): pass

    async def wait_for_function(self, expression, arg=None, timeout=None):
        if "speedPercent" in expression and not self.vitesse_retenue:
            raise TimeoutError("vitesse non retenue")
        self.actions.append(("attente", expression[:30]))


def test_banque_preparer_envoi_regle_la_vitesse_apres_la_mission_et_avant_le_chargement(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, construction

    etat = {"navires": {"202": 5}, "cible": {"galaxy": 3, "system": 190, "position": 15, "type": 3}, "mission": 4, "vitesse": 6,
            "envoi_possible": True, "chargement": {"metal": 1, "crystal": 2, "deuterium": 3}}

    async def evaluer(page, script, argument=None): return etat

    async def taper(page, selecteur, valeur): page.actions.append(("saisie", selecteur, valeur))

    monkeypatch.setattr(construction, "_evaluer", evaluer)
    monkeypatch.setattr(bf.expeditions, "_taper", taper)
    page = _PageEnvoiBanque()
    asyncio.run(bf.preparer_envoi(page, {"202": 5}, (3, 190, 15), 6))
    clics = [a[1] for a in page.actions if a[0] == "clic"]
    assert clics.index("#missionButton4") < clics.index("#speedPercentage .step[data-step='6']") < clics.index("#selectMaxMetal")
    assert "#sendFleet" not in clics  # préparer n'envoie jamais
    refuse = _PageEnvoiBanque(vitesse_retenue=False)
    with pytest.raises(bf.EnvoiRefuse, match="60 %"):
        asyncio.run(bf.preparer_envoi(refuse, {"202": 5}, (3, 190, 15), 6))
    assert "#selectMaxMetal" not in [a[1] for a in refuse.actions if a[0] == "clic"]  # rien chargé, rien envoyé
    etat["vitesse"] = 3  # le jeu affiche une autre vitesse que celle voulue : refusé avant d'envoyer
    with pytest.raises(bf.EnvoiRefuse, match="60 %"):
        asyncio.run(bf.preparer_envoi(_PageEnvoiBanque(), {"202": 5}, (3, 190, 15), 6))


# --- Banque flotte : durées de vol variables (GRAZI-92) -----------------------------------------------------------------

H = 3600
# Durées (en secondes) que le jeu calcule pour les 10 pas de vitesse : elles sont proportionnelles à 1 / pas (comme calcDuration).
DUREES_JEU = {pas: round(36 * H / pas) for pas in range(1, 11)}  # 36 h à 10 %, 3 h 36 min à 100 %


def test_banque_duree_choix_du_pas_dans_l_intervalle_et_variete():
    from bogam import banque_flotte as bf

    contrainte = {"min": 6 * H, "max": 24 * H, "pas_min": 1, "pas_max": 10}
    pas = {bf.choisir_pas(DUREES_JEU, contrainte) for _ in range(500)}
    assert pas <= {2, 3, 4, 5, 6} and len(pas) >= 3  # 36/2 = 18 h … 36/6 = 6 h : seuls ces pas rentrent, et ils varient
    assert all(contrainte["min"] <= DUREES_JEU[p] <= contrainte["max"] for p in pas)
    assert bf.choisir_pas(DUREES_JEU, contrainte, tirer=lambda a, b: a) == 6 and bf.choisir_pas(DUREES_JEU, contrainte, tirer=lambda a, b: b) == 2
    assert bf.choisir_pas(DUREES_JEU, {**contrainte, "pas_min": 4, "pas_max": 10}, tirer=lambda a, b: b) == 4  # la plage de vitesse reste respectée
    assert bf.choisir_pas(DUREES_JEU, {**contrainte, "min": 40 * H, "max": 60 * H}) is None  # plus long que le plus lent
    assert bf.choisir_pas(DUREES_JEU, {**contrainte, "min": 1 * H, "max": 2 * H}) is None  # plus court que le plus rapide
    assert bf.choisir_pas({}, contrainte) is None and bf.choisir_pas({1: "x", 2: None}, contrainte) is None


def test_banque_duree_textes_et_contrainte():
    from bogam import banque_flotte as bf

    assert bf.duree_affichee_secondes("73:02:05 h") == 262925 and bf.duree_affichee_secondes("0:00:00 h") == 0
    assert bf.duree_affichee_secondes("-") is None and bf.duree_affichee_secondes(None) is None
    assert bf.texte_duree(30 * 60) == "30 min" and bf.texte_duree(6 * H + 1800) == "6 h 30 min" and bf.texte_duree(100 * H + 5 * 60) == "4 j 4 h 05 min"
    assert bf.contrainte_duree({"duree_min": None, "duree_max": None, "vitesse_min": 1, "vitesse_max": 10}) is None
    assert bf.contrainte_duree({"duree_min": 6, "duree_max": 72, "vitesse_min": 2, "vitesse_max": 9}) == {"min": 6 * H, "max": 72 * H, "pas_min": 2, "pas_max": 9}


def test_banque_duree_reglages_validation_et_page(client):
    from bogam import banque_flotte as bf, construction as c, reglages

    cl, _, _ = client
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    for mauvaises in ((6, None), (None, 6), (0, 5), (10, 5), (5, 24 * 60 + 1), (True, 5)):
        with pytest.raises(reglages.ErreurReglages):
            bf.enregistrer(["11", "12"], ["202"], False, 1, 10, *mauvaises)
    assert bf.reglage()["duree_min"] is None  # rien n'a été écrit
    bf.enregistrer(["11", "12"], ["202"], False, 1, 10, 6, 72)
    assert (bf.reglage()["duree_min"], bf.reglage()["duree_max"]) == (6, 72)
    reglages._ecrire_fichier(bf.FICHIER, {**reglages._lire_fichier(bf.FICHIER), "duree_min": 90, "duree_max": 5})  # fichier abîmé : ignoré
    assert (bf.reglage()["duree_min"], bf.reglage()["duree_max"]) == (None, None)
    base = {"lune": ["11", "14"], "navire": ["202"]}
    page = cl.get("/reglages?section=banque_flotte").text
    assert 'name="duree_min"' in page and 'name="duree_max"' in page and 'name="duree_min_unite"' in page
    ok = cl.post("/reglages/banque_flotte", data={**base, "duree_min": "6", "duree_min_unite": "h", "duree_max": "3", "duree_max_unite": "j"}, follow_redirects=False)
    assert ok.status_code == 303 and (bf.reglage()["duree_min"], bf.reglage()["duree_max"]) == (6, 72)
    page = cl.get("/reglages?section=banque_flotte").text
    assert 'name="duree_max" min="1" step="1" value="3"' in page and 'name="duree_min" min="1" step="1" value="6"' in page and '<option value="j" selected>' in page
    vide = cl.post("/reglages/banque_flotte", data={**base, "duree_min": "", "duree_max": ""}, follow_redirects=False)
    assert vide.status_code == 303 and bf.reglage()["duree_min"] is None  # les deux vides : pas de durée voulue
    for mauvaise in ({"duree_min": "6"}, {"duree_min": "abc", "duree_max": "5"}, {"duree_min": "9", "duree_max": "5"}, {"duree_min": "2", "duree_max": "5", "duree_max_unite": "x"},
                     {"duree_min": "1", "duree_max": "100", "duree_max_unite": "j"}):
        refus = cl.post("/reglages/banque_flotte", data={**base, **mauvaise})
        assert refus.status_code == 400 and "durée" in refus.text.lower() and "Rien n'a été enregistré" in refus.text


def test_banque_duree_passage_envoie_avec_l_intervalle_et_garde_l_heure_d_arrivee(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf

    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
        apres={"11": _lu_banque(navires={"202": 0, "203": 0})})
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 1, 10, 6, 72)
    bf._vols.clear()
    avant = int(time.time())
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    envoi = [a for a in actions if a[0] == "envoyer"][0]
    assert envoi[5] == {"min": 6 * H, "max": 72 * H, "pas_min": 1, "pas_max": 10} and envoi[4] is None  # le pas est choisi dans la page, d'après le jeu
    vols = bf.vols_en_cours()
    destination = "12" if envoi[3] == (2, 179, 15) else "14"
    assert list(vols) == [destination] and vols[destination]["depuis"] == "11" and vols[destination]["duree"] == 39 * H
    assert avant + 39 * H <= vols[destination]["arrivee"] <= time.time() + 39 * H
    assert any("vol de 1 j 15 h 00 min" in l and "arrivée prévue vers" in l for l in bf.journal)


def test_banque_duree_essaie_une_autre_lune_puis_n_envoie_rien_et_le_dit(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    etats = {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})}
    # Une seule des deux destinations n'a pas de durée possible : l'envoi se fait vers l'autre, quel que soit le tirage.
    for _ in range(12):
        contexte, actions = _preparer_banque(monkeypatch, etats, apres={"11": _lu_banque(navires={"202": 0, "203": 0})}, sans_duree={(2, 179, 15)})
        bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 1, 10, 6, 72)
        assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
        assert [a[3] for a in actions if a[0] == "envoyer"] == [(3, 190, 15)] and not bf.suspension["raison"]
    # Aucune destination n'a de durée possible : rien n'est envoyé, pas de suspension, un message clair (une seule fois).
    bf._vols.clear()
    contexte, actions = _preparer_banque(monkeypatch, etats, sans_duree={(2, 179, 15), (3, 190, 15)})
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 1, 10, 6, 72)
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0
    assert not [a for a in actions if a[0] == "envoyer"] and len([a for a in actions if a[0] == "sans_duree"]) == 2
    assert not bf.suspension["raison"] and bf.vols_en_cours() == {}
    assert any("rien n'est envoyé" in l and "entre 6 h 00 min et 3 j" in l for l in bf.journal)
    asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert sum("rien n'est envoyé" in l for l in bf.journal) == 1
    assert [a for a in contexte.page.adresses if a.endswith("component=fleetdispatch&cp=11")]  # chaque essai repart d'une page Flotte propre


def test_banque_duree_depart_d_urgence_part_meme_sans_duree_possible(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
        apres={"11": _lu_banque(navires={"202": 0, "203": 0})}, sans_duree={(2, 179, 15), (3, 190, 15)})
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 1, 10, 6, 72)
    lunes = [m for m in bf._lunes_connues()]

    async def urgence():
        page = await contexte.new_page()
        await page.goto(bf.adresse_flotte("s1-fr.ogame.gameforge.com", "11"))
        return await bf._renvoyer(page, "s1-fr.ogame.gameforge.com", lunes, lunes[0], bf.reglage(), _lu_banque(), {"202": 767990, "203": 1406088}, " — départ immédiat : attaque annoncée")

    assert asyncio.run(urgence()) == "envoyee"
    envoi = [a for a in actions if a[0] == "envoyer"]
    assert len(envoi) == 1 and envoi[0][5] is None and 1 <= envoi[0][4] <= 10  # vitesse au hasard, sans intervalle
    assert any("hors de l'intervalle" in l and "départ immédiat" in l for l in bf.journal)


def test_banque_duree_preparer_envoi_choisit_le_pas_d_apres_les_durees_du_jeu(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, construction

    etat = {"navires": {"202": 5}, "cible": {"galaxy": 3, "system": 190, "position": 15, "type": 3}, "mission": 4, "vitesse": 2,
            "duree": 18 * H, "duree_affichee": "18:00:00 h", "envoi_possible": True, "chargement": {"metal": 1, "crystal": 2, "deuterium": 3}}
    durees = {"valeurs": DUREES_JEU}

    async def evaluer(page, script, argument=None): return durees["valeurs"] if "calcDuration" in script else etat

    async def taper(page, selecteur, valeur): page.actions.append(("saisie", selecteur, valeur))

    monkeypatch.setattr(construction, "_evaluer", evaluer)
    monkeypatch.setattr(bf.expeditions, "_taper", taper)
    contrainte = {"min": 17 * H, "max": 19 * H, "pas_min": 1, "pas_max": 10}  # seul le pas 2 (18 h) convient
    page = _PageEnvoiBanque()
    lu = asyncio.run(bf.preparer_envoi(page, {"202": 5}, (3, 190, 15), None, contrainte))
    clics = [a[1] for a in page.actions if a[0] == "clic"]
    assert clics.index("#missionButton4") < clics.index("#speedPercentage .step[data-step='2']") < clics.index("#selectMaxMetal") and lu["duree"] == 18 * H
    assert "#sendFleet" not in clics
    with pytest.raises(bf.AucuneDuree):  # aucun pas ne rentre : refus avant tout réglage de vitesse ou de chargement
        refuse = _PageEnvoiBanque()
        asyncio.run(bf.preparer_envoi(refuse, {"202": 5}, (3, 190, 15), None, {**contrainte, "min": 100 * H, "max": 200 * H}))
    assert not [a for a in refuse.actions if a[0] == "clic" and ("speedPercentage" in a[1] or "selectMax" in a[1])]
    for mauvais in ({"duree_affichee": "20:00:00 h"}, {"duree_affichee": "-"}, {"duree": 30 * H, "duree_affichee": "30:00:00 h"}):
        etat.update(mauvais)  # la durée relue après le clic sort de l'intervalle ou ne correspond pas : l'envoi est refusé
        with pytest.raises(bf.EnvoiRefuse, match="durée"):
            asyncio.run(bf.preparer_envoi(_PageEnvoiBanque(), {"202": 5}, (3, 190, 15), None, contrainte))
        etat.update(duree=18 * H, duree_affichee="18:00:00 h")


def test_banque_duree_composition_variable_envoie_tout_quel_que_soit_le_nombre(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    for navires in ({"202": 3}, {"202": 12, "203": 1}, {"203": 5_000_000, "210": 9}):
        contexte, actions = _preparer_banque(
            monkeypatch, {"11": _lu_banque(navires=navires), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
            apres={"11": _lu_banque(navires={i: 0 for i in navires})})
        bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 1, 10, 6, 72)
        assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
        assert [a[2] for a in actions if a[0] == "envoyer"] == [{i: n for i, n in navires.items() if i in ("202", "203")}]  # types cochés seulement, tous


# --- Banque flotte : sécurité, repartir si la lune est attaquée (GRAZI-91) ---------------------------------------------


def _ligne_evenement(numero, mission, classe="hostile", retour="false", coord="[2:98:15]", icone="moon", arrivee=1795977457):
    """Une ligne de la liste des événements, avec la mise en page OBSERVÉE sur la banque (29/11/2026) ; seule la classe « hostile » est supposée."""
    return f"""<tr class="eventFleet" id="eventRow-{numero}"
    data-mission-type="{mission}"
    data-return-flight="{retour}"
    data-arrival-time="{arrivee}"
>
        <td class="countDown">
        <span id="counter-eventlist-{numero}" class="{classe} textBeefy">Chargement...</span>
    </td>
    <td class="arrivalTime">19:37:37 </td>
    <td class="originFleet"><figure class="planetIcon planet"></figure>Colonie</td>
    <td class="coordsOrigin"><a href="x" target="_top">[9:9:9]</a></td>
    <td class="detailsFleet"><span>12</span></td>
    <td class="destFleet"><figure class="planetIcon {icone} tooltip js_hideTipOnMobile" title="x"></figure>x</td>
    <td class="destCoords">
    <a href="x" target="_top">
        {coord}
    </a>
</td>
</tr>
"""


def _reponse_evenements(*lignes):
    import json
    return json.dumps({"content": {"eventlist": '<table id="eventContent"><tbody>' + "".join(lignes) + "</tbody></table>"}, "target": "eventlist"})


LUNES_SECURITE = [
    {"cp": "11", "nom": "Lune de G2-98", "coord": "[2:98:15]"},
    {"cp": "12", "nom": "Lune de Colonie", "coord": "[2:179:15]"},
    {"cp": "14", "nom": "Lune de G3-190", "coord": "[3:190:15]"},
]


def test_banque_securite_seule_une_attaque_hostile_sur_une_lune_du_trajet_compte():
    from bogam import banque_flotte as bf

    def n(*lignes):
        return [(a["id"], a["mission"], a["lune"]["cp"]) for a in bf.attaques_sur_lunes(_reponse_evenements_html(*lignes), LUNES_SECURITE)]

    def _reponse_evenements_html(*lignes):
        return "".join(lignes)

    assert n(_ligne_evenement(1, 1)) == [("1", 1, "11")]  # attaque sur la lune de la banque
    assert n(_ligne_evenement(2, 2, coord="[3:190:15]")) == [("2", 2, "14")]  # attaque groupée sur une autre lune du trajet
    assert n(_ligne_evenement(3, 6)) == []  # espionnage
    assert n(_ligne_evenement(4, 1, icone="planet")) == []  # attaque sur la PLANÈTE (mêmes coordonnées que la lune)
    assert n(_ligne_evenement(5, 1, coord="[7:7:7]")) == []  # une lune qui n'est pas dans le trajet
    assert n(_ligne_evenement(6, 1, classe="friendly")) == [] and n(_ligne_evenement(7, 1, classe="neutral")) == []  # propre flotte
    assert n(_ligne_evenement(8, 1, retour="true")) == []  # une flotte ennemie qui rentre n'attaque pas
    assert n(_ligne_evenement(9, 4, classe="friendly", coord="[3:190:15]")) == []  # la banque elle-même qui arrive
    assert n("", _ligne_evenement(10, 1, arrivee=2000), _ligne_evenement(11, 2, arrivee=1000)) == [("11", 2, "11"), ("10", 1, "11")]  # la plus proche d'abord
    assert bf.attaques_sur_lunes("", LUNES_SECURITE) == []


def test_banque_securite_lecture_des_reponses_du_jeu():
    from bogam import banque_flotte as bf

    assert bf.nombre_hostiles('{"components":[],"hostile":0,"neutral":5,"friendly":9}') == 0
    assert bf.nombre_hostiles('{"hostile":2}') == 2
    assert bf.nombre_hostiles("<html>connexion</html>") is None and bf.nombre_hostiles('{"hostile":"2"}') is None
    assert bf.html_evenements(_reponse_evenements(_ligne_evenement(1, 1))).count("eventFleet") == 1
    assert bf.html_evenements("pas du json") is None and bf.html_evenements('{"content":{}}') is None
    assert 20 <= bf.delai_surveillance() <= 40


class _ReponseJeu:
    def __init__(self, texte, ok=True): self._t, self.ok = texte, ok
    async def text(self): return self._t


class _ContexteLecture:
    """Contexte du joueur : `request.get` renvoie le petit compteur puis la liste des événements."""

    def __init__(self, hostiles, evenements, ok=True):
        import json
        self.adresses, self._ok = [], ok
        self._reponses = {"fetchEventBox": json.dumps({"components": [], "hostile": hostiles, "neutral": 5, "friendly": 9}), "catchEvents": evenements}
        self.request = self

    async def get(self, adresse, **_):
        self.adresses.append(adresse)
        cle = "fetchEventBox" if "fetchEventBox" in adresse else "catchEvents"
        return _ReponseJeu(self._reponses[cle], self._ok)


def _surveiller(monkeypatch, contexte_lecture, etats, apres=None, quai=("11",), refus=None):
    import asyncio
    from bogam import banque_flotte as bf

    contexte, actions = _preparer_banque(monkeypatch, etats, apres, refus)
    bf._a_quai.clear(); bf._alertes_vues.clear(); bf._a_quai.update(quai)
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, 3, 3)
    bf._a_quai.update(quai)  # enregistrer remet le suivi à zéro

    async def ouvrir(): return contexte

    contexte.close = lambda: asyncio.sleep(0)
    return asyncio.run(bf.surveiller(contexte_lecture, "s1-fr.ogame.gameforge.com", ouvrir)), actions, contexte


def test_banque_securite_attaque_sur_la_lune_de_la_banque_la_renvoie_tout_de_suite(client, monkeypatch):
    from bogam import banque_flotte as bf

    lecture = _ContexteLecture(1, _reponse_evenements(_ligne_evenement(77, 1), _ligne_evenement(78, 6)))
    partis, actions, _ = _surveiller(
        monkeypatch, lecture, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
        apres={"11": _lu_banque(navires={"202": 0, "203": 0})})
    assert partis == 1
    envois = [a for a in actions if a[0] == "envoyer"]
    assert len(envois) == 1 and envois[0][:3] == ("envoyer", "11", {"202": 767990, "203": 1406088}) and envois[0][3] in {(2, 179, 15), (3, 190, 15)}
    assert any("ALERTE" in l and "attaque ennemie sur Lune de G2-98" in l for l in bf.journal)
    assert any("flotte renvoyée vers" in l and "départ immédiat" in l for l in bf.journal)
    assert "11" not in bf._a_quai  # plus à quai : la surveillance s'arrête
    assert any("fetchEventBox" in a for a in lecture.adresses) and any("catchEvents" in a for a in lecture.adresses)


def test_banque_securite_ne_renvoie_pas_vers_une_lune_aussi_attaquee_s_il_y_a_le_choix(client, monkeypatch):
    lecture = _ContexteLecture(2, _reponse_evenements(_ligne_evenement(1, 1), _ligne_evenement(2, 2, coord="[2:179:15]")))
    partis, actions, _ = _surveiller(
        monkeypatch, lecture, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
        apres={"11": _lu_banque(navires={"202": 0, "203": 0})})
    assert partis == 1 and [a[3] for a in actions if a[0] == "envoyer"] == [(3, 190, 15)]  # la seule lune non attaquée


def test_banque_securite_n_envoie_rien_pour_espionnage_planete_ou_autre_lune(client, monkeypatch):
    from bogam import banque_flotte as bf

    etats = {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})}
    for lignes in ((_ligne_evenement(1, 6),), (_ligne_evenement(2, 1, icone="planet"),), (_ligne_evenement(3, 1, coord="[3:190:15]"),)):
        partis, actions, _ = _surveiller(monkeypatch, _ContexteLecture(1, _reponse_evenements(*lignes)), etats, quai=("11",))
        assert partis == 0 and not [a for a in actions if a[0] == "envoyer"]
        if "[3:190:15]" not in lignes[0]:
            assert any("aucune n'est une attaque sur une lune de la banque" in l for l in bf.journal)
        else:  # attaque sur une AUTRE lune du trajet, où la banque n'est pas : l'alerte est notée, la banque (lune 11) ne bouge pas
            assert any("ALERTE" in l for l in bf.journal) and "11" in bf._a_quai


def test_banque_securite_pas_de_lecture_si_la_banque_n_est_pas_a_quai_ni_si_aucun_hostile(client, monkeypatch):
    from bogam import banque_flotte as bf

    etats = {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})}
    lecture = _ContexteLecture(1, _reponse_evenements(_ligne_evenement(1, 1)))
    partis, actions, _ = _surveiller(monkeypatch, lecture, etats, quai=())
    assert partis == 0 and lecture.adresses == [] and not actions  # pas à quai : aucune lecture, aucun envoi
    assert not bf.a_surveiller()
    lecture = _ContexteLecture(0, _reponse_evenements(_ligne_evenement(1, 1)))
    partis, actions, _ = _surveiller(monkeypatch, lecture, etats, quai=("11",))
    assert partis == 0 and len(lecture.adresses) == 1 and "fetchEventBox" in lecture.adresses[0] and not actions  # un seul petit appel
    assert bf.a_surveiller()


def test_banque_securite_la_banque_n_est_plus_sur_la_lune_attaquee_rien_n_est_envoye(client, monkeypatch):
    from bogam import banque_flotte as bf

    lecture = _ContexteLecture(1, _reponse_evenements(_ligne_evenement(1, 1)))
    partis, actions, _ = _surveiller(
        monkeypatch, lecture, {"11": _lu_banque(navires={"202": 0, "203": 0}), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})})
    assert partis == 0 and not [a for a in actions if a[0] == "envoyer"] and "11" not in bf._a_quai


def test_banque_securite_alerte_si_les_slots_sont_pleins_ou_si_le_depart_est_refuse(client, monkeypatch):
    from bogam import banque_flotte as bf

    lecture = _ContexteLecture(1, _reponse_evenements(_ligne_evenement(1, 1)))
    pleins = _lu_banque(flottes=26, maxFlottes=26)
    partis, actions, _ = _surveiller(monkeypatch, lecture, {"11": pleins, "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})})
    assert partis == 0 and not actions[1:] and any("ne peut pas partir" in l and "slots" in l for l in bf.journal)
    partis, actions, _ = _surveiller(
        monkeypatch, _ContexteLecture(1, _reponse_evenements(_ligne_evenement(1, 1))),
        {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})}, refus="la vitesse voulue n'a pas été retenue")
    assert partis == 0 and any("le départ a été refusé" in l for l in bf.journal) and "11" in bf._a_quai


def test_banque_securite_reponse_illisible_ou_suspension_n_envoient_rien(client, monkeypatch):
    from bogam import banque_flotte as bf

    etats = {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})}
    partis, actions, _ = _surveiller(monkeypatch, _ContexteLecture(1, "{", ok=False), etats)
    assert partis == 0 and not actions and any("n'a pas pu être lue" in l for l in bf.journal)
    bf.suspendre("test")
    assert not bf.a_surveiller()  # suspendue : plus de surveillance ni d'envoi
    bf.lever_suspension()


def test_banque_passage_note_la_banque_a_quai_puis_l_oublie_une_fois_partie(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf

    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
        apres={"11": _lu_banque(navires={"202": 0, "203": 0})})
    bf._a_quai.clear()
    asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert bf._a_quai == set()  # elle est partie : plus à quai
    bf._a_quai.update({"12"})
    contexte, _ = _preparer_banque(monkeypatch, {"11": _lu_banque(), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})},
                                   refus="rien ne part")
    bf._a_quai.clear(); bf._a_quai.add("12")
    asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert bf._a_quai == {"11"}  # vue sur la lune 11 (départ refusé : toujours à quai), absente de la lune 12


def test_banque_securite_la_boucle_respecte_l_interrupteur_le_planning_et_la_presence_a_quai(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, construction as c, ecran as module, fonctionnalites as f, planning

    bf.journal.clear(); bf._a_quai.clear()
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    bf.enregistrer(["11", "12", "14"], ["202"], False)
    appels = []

    async def faux_regard(contexte, hote, ouvrir): appels.append(hote); return 0

    monkeypatch.setattr(bf, "surveiller", faux_regard)
    monkeypatch.setattr(bf, "delai_surveillance", lambda: 0.01)

    def lancer():
        async def scenario():
            e = module.Ecran()
            contexte = object()
            e._contexte, e.hote_jeu = contexte, "s288-fr.ogame.gameforge.com"
            tache = asyncio.ensure_future(e._boucle_securite_banque(contexte))
            await asyncio.sleep(0.15)
            e._contexte = None
            await tache
        asyncio.run(scenario())

    f.enregistrer("banque_flotte", {"actif": "1", "h_min": "0", "m_min": "5", "h_max": "0", "m_max": "5"})
    lancer()
    assert appels == []  # banque pas à quai : aucune surveillance
    bf._a_quai.add("11")
    lancer()
    assert appels and all(h == "s288-fr.ogame.gameforge.com" for h in appels)  # à quai : la surveillance tourne
    appels.clear()
    f.enregistrer("banque_flotte", {"actif": "", "h_min": "0", "m_min": "5", "h_max": "0", "m_max": "5"})
    lancer()
    assert appels == []  # interrupteur éteint : rien
    bf._a_quai.clear()


def test_banque_securite_la_meme_alerte_n_est_notee_qu_une_fois(client, monkeypatch):
    from bogam import banque_flotte as bf

    etats = {"11": _lu_banque(navires={"202": 0}), "12": _lu_banque(cp="12", navires={}), "14": _lu_banque(cp="14", navires={})}
    lecture = _ContexteLecture(1, _reponse_evenements(_ligne_evenement(5, 1)))
    _surveiller(monkeypatch, lecture, etats, quai=("11",))
    bf._a_quai.add("11")
    import asyncio
    async def ouvrir(): return _ContexteDecouverte()
    asyncio.run(bf.surveiller(lecture, "s1-fr.ogame.gameforge.com", ouvrir))
    assert sum("ALERTE : attaque ennemie" in l for l in bf.journal) == 1


# --- Banque flotte : regroupement des ressources (GRAZI-93) -------------------------------------------------------------

REG = {"actif": True, "seuil": 10, "reste": 1, "ecart": 10, "quai_max": 60}


def _lu_planete(cp, ressources=(0, 0, 0), navires=None, **remplace):
    """Page Flotte d'une PLANÈTE (même mise en page que celle d'une lune, type 1) avec ses ressources."""
    lu = {"cp": cp, "planete": {"galaxy": 3, "system": 190, "position": 15, "type": 1, "name": "P"}, "flottes": 14, "maxFlottes": 26, "vacances": False,
          "navires": navires if navires is not None else {"202": 100, "203": 50, "210": 3},
          "ressources": {"metal": ressources[0], "crystal": ressources[1], "deuterium": ressources[2]}}
    lu.update(remplace)
    return lu


def test_regroupement_decider_depart_au_plus_proche_de_l_arrivee_de_la_banque():
    from bogam import regroupement as rg

    durees = {pas: round(36 * H / pas) for pas in range(1, 11)}  # 36 h à 10 % … 3 h 36 min à 100 %
    verdict, pas, attente, _ = rg.decider_depart(durees, 10 * H, 600)
    assert (verdict, pas) == ("attendre", 4) and attente == pytest.approx(H)  # le pas 4 dure 9 h : on attend 1 h pour arriver pile
    assert rg.decider_depart(durees, 9 * H + 30, 600)[:2] == ("envoyer", 4)  # le départ idéal est dans la minute : on part
    assert rg.decider_depart(durees, 40 * H, 600)[:2] == ("attendre", 1)  # le plus lent suffit : on attend avant de partir
    assert rg.decider_depart(durees, 3 * H + 36 * 60 - 120, 600)[:2] == ("envoyer", 10)  # trop tard de 2 min, dans l'écart : pleine vitesse
    verdict, pas, _, raison = rg.decider_depart(durees, H, 600)  # trop tard de 2 h 36 min : on n'envoie pas
    assert verdict == "abandon" and pas is None and "après la banque" in raison
    assert rg.decider_depart({}, H, 600)[0] == "abandon" and rg.decider_depart({1: "x", 2: None, 3: 0}, H, 600)[0] == "abandon"


def test_regroupement_conforme_refuse_au_moindre_doute():
    import time
    from bogam import regroupement as rg

    base = {"navires": {"202": 5}, "cible": {"galaxy": 3, "system": 190, "position": 15, "type": 1}, "mission": 3, "vitesse": 4, "duree": 600,
            "chargement": {"metal": 1, "crystal": 0, "deuterium": 0}, "envoi_possible": True}
    coord = (3, 190, 15)
    assert rg.conforme(base, {"202": 5}, coord, 1, 4) == ""
    for changement, motif in (({"navires": {"202": 4}}, "vaisseaux"), ({"cible": {**base["cible"], "type": 3}}, "type"), ({"cible": {**base["cible"], "system": 1}}, "destination"),
                              ({"mission": 4}, "Transporter"), ({"vitesse": 5}, "vitesse"), ({"chargement": {"metal": 0, "crystal": 0, "deuterium": 0}}, "rien"),
                              ({"duree": None}, "durée"), ({"envoi_possible": False}, "bouton")):
        assert motif in rg.conforme({**base, **changement}, {"202": 5}, coord, 1, 4)
    assert rg.conforme(None, {"202": 5}, coord, 1, 4) != ""
    assert rg.conforme(base, {"202": 5}, coord, 1, 4, (time.time() + 600, 300)) == ""  # arrive pile
    assert "après la banque" in rg.conforme(base, {"202": 5}, coord, 1, 4, (time.time() + 100, 300))  # arrive 500 s trop tard
    assert rg.conforme(base, {"202": 5}, coord, 1, 4, (time.time() + 5000, 300)) == ""  # trop tôt n'est pas refusé (la phase 2 attend)


def test_regroupement_lectures_pures(client):
    from bogam import banque_flotte as bf, construction as c, regroupement as rg

    c.enregistrer_catalogue(CATALOGUE_LUNES)
    assert rg.planete_de_lune("14") == {"cp": "4", "nom": "G3-190", "coord": "[3:190:15]"} and rg.planete_de_lune("99") is None
    assert [p["cp"] for p in rg.autres_planetes("4")] == ["1", "2", "3"]
    assert rg.total_ressources(_lu_planete("1", (5, 6, 7))) == 18 and rg.total_ressources(_lu_planete("1", (5, None, 7))) is None and rg.total_ressources(None) is None
    assert rg.transporteurs(_lu_planete("1")) == {"202": 100, "203": 50} and rg.transporteurs(_lu_planete("1", navires={"210": 3})) == {}
    assert rg.verifier_page(_lu_planete("1"), "1", True) == ""
    assert "pas une planète" in rg.verifier_page(_lu_banque(cp="11"), "11", True) and "pas une lune" in rg.verifier_page(_lu_planete("1"), "1", False)
    assert "pas celle demandée" in rg.verifier_page(_lu_planete("2"), "1", True) and "vacances" in rg.verifier_page(_lu_planete("1", vacances=True), "1", True)
    assert "slots" in rg.verifier_page(_lu_planete("1", flottes=26), "1", True) and rg.verifier_page(None, "1", True) != ""


def test_regroupement_reglages_validation_et_page(client):
    from bogam import banque_flotte as bf, construction as c, reglages

    cl, _, _ = client
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    for cle in ("seuil", "reste", "ecart", "quai_max"):
        for mauvaise in (0, -1, None, True, 10**9):
            with pytest.raises(reglages.ErreurReglages):
                bf.enregistrer(["11", "12"], ["202"], False, regroupement={**REG, cle: mauvaise})
    assert bf.reglage()["regroupement"]["actif"] is False  # rien n'a été écrit
    bf.enregistrer(["11", "12"], ["202"], False, regroupement={**REG, "seuil": 25, "quai_max": 90})
    assert bf.reglage()["regroupement"] == {"actif": True, "seuil": 25, "reste": 1, "ecart": 10, "quai_max": 90}
    bf.enregistrer(["11", "12"], ["202"], False)  # sans regroupement : celui du fichier est gardé
    assert bf.reglage()["regroupement"]["seuil"] == 25
    reglages._ecrire_fichier(bf.FICHIER, {**reglages._lire_fichier(bf.FICHIER), "regroupement": {"actif": "oui", "seuil": -3, "reste": "x", "ecart": 99999, "quai_max": 5}})
    assert bf.reglage()["regroupement"] == {"actif": False, "seuil": 10, "reste": 1, "ecart": 10, "quai_max": 5}  # valeurs abîmées : défauts
    page = cl.get("/reglages?section=banque_flotte").text
    for champ in ("regroupement_actif", "regroupement_seuil", "regroupement_reste", "regroupement_ecart", "regroupement_quai_max"):
        assert f'name="{champ}"' in page
    base = {"lune": ["11", "14"], "navire": ["202"]}
    ok = cl.post("/reglages/banque_flotte", data={**base, "regroupement_actif": "1", "regroupement_seuil": "30", "regroupement_reste": "2",
                                                  "regroupement_ecart": "5", "regroupement_quai_max": "45"}, follow_redirects=False)
    assert ok.status_code == 303 and bf.reglage()["regroupement"] == {"actif": True, "seuil": 30, "reste": 2, "ecart": 5, "quai_max": 45}
    page = cl.get("/reglages?section=banque_flotte").text
    assert 'name="regroupement_seuil" min="1" step="1" value="30"' in page and 'name="regroupement_actif" value="1" checked' in page
    for mauvais in ({"regroupement_seuil": "abc"}, {"regroupement_reste": "0"}, {"regroupement_ecart": ""}, {"regroupement_quai_max": "-5"}):
        refus = cl.post("/reglages/banque_flotte", data={**base, **mauvais})
        assert refus.status_code == 400 and "Regroupement" in refus.text and "Rien n'a été enregistré" in refus.text
    assert bf.reglage()["regroupement"]["seuil"] == 30


def _preparer_regroupement(monkeypatch, planetes, apres=None, refus=None):
    """`planetes` : {cp de la planète: lecture de sa page Flotte} ; une planète d'où l'on a envoyé est relue avec `apres`.
    `envoyer` (qui clique dans le vrai code) est remplacé : elle appelle `choisir` avec les durées du jeu, comme `preparer`."""
    from bogam import banque_flotte as bf, construction as c, regroupement as rg

    bf.journal.clear(); bf._derniere_decision.clear(); bf.lever_suspension(); rg.lever_suspension()
    for dico in (rg._suivi, rg._quai, rg._attendu, rg._verifie, bf._vols):
        dico.clear()
    bf._a_quai.clear()
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, regroupement=REG)
    contexte = _ContexteDecouverte()
    actions, envoyees = [], set()
    durees = {pas: round(36 * H / pas) for pas in range(1, 11)}  # planète → planète : 36 h à 10 %

    async def lire(page):
        cp = page.adresses[-1].split("cp=")[-1]
        actions.append(("lire", cp))
        return (apres or {}).get(cp, planetes[cp]) if cp in envoyees else planetes[cp]

    async def envoyer(page, plan, coord, type_cible, choisir, arrivee=None):
        cp = page.adresses[-1].split("cp=")[-1]
        if refus:
            raise bf.EnvoiRefuse(refus)
        pas = choisir(durees if coord != (3, 190, 15) or type_cible != 3 else {10: 40})  # vers la lune de la même planète : 40 s
        actions.append(("envoyer", cp, dict(plan), coord, type_cible, pas))
        envoyees.add(cp)
        return {"chargement": {"metal": 5 * 10**7, "crystal": 0, "deuterium": 0}, "vitesse": pas, "duree": durees[pas] if type_cible != 3 else 40}

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(rg, "lire_etat", lire)
    monkeypatch.setattr(rg, "envoyer", envoyer)
    monkeypatch.setattr(rg.humain, "pause", sans_pause)
    return contexte, actions


PLANETES_REG = {"1": _lu_planete("1", (6 * 10**7, 0, 0)), "2": _lu_planete("2", (10**6, 0, 0)), "3": _lu_planete("3", (9 * 10**7, 0, 0), navires={"210": 3}),
                "4": _lu_planete("4", (3 * 10**7, 0, 0))}


def test_regroupement_phase_1_attend_le_bon_moment_puis_envoie_vers_la_planete_d_arrivee(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    contexte, actions = _preparer_regroupement(monkeypatch, PLANETES_REG, apres={"1": _lu_planete("1", (10, 0, 0), flottes=15)})
    arrivee = int(time.time()) + 10 * H  # la banque arrive dans 10 h vers la lune 14 (planète 4)
    bf._vols["14"] = {"depuis": "11", "duree": 20 * H, "arrivee": arrivee, "vitesse": 3}
    assert rg.a_faire() and {t[3]["cp"] for t in rg.taches(bf.reglage())} == {"1", "2", "3"}  # jamais la planète d'arrivée (4)
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False)
    suivi = rg._suivi["14"]["planetes"]
    assert suivi["1"]["etat"] == "attente" and 3000 < suivi["1"]["reveil"] - time.time() < 3700  # départ dans ~1 h (pas 4 = 9 h de vol)
    assert suivi["2"]["etat"] == "sous_seuil" and suivi["3"]["etat"] == "abandon"  # 1 M < seuil de 10 M ; aucun transporteur
    assert not [a for a in actions if a[0] == "envoyer"] or all(a[0] != "envoyer" or a[1] != "1" for a in actions)
    assert any("départ prévu vers" in l and "40 %" in l for l in bf.journal) and any("aucun petit ni grand transporteur" in l for l in bf.journal)
    assert not rg.a_faire()  # rien à regarder avant l'heure de départ
    # L'heure approche (il reste 9 h 00 min 30 s avant la banque) : les transporteurs partent, au pas 4, vers la planète d'arrivée.
    bf._vols["14"]["arrivee"] = rg._suivi["14"]["arrivee"] = int(time.time()) + 9 * H + 30
    suivi["1"]["reveil"] = 0
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (1, False)
    envoi = [a for a in actions if a[0] == "envoyer"]
    assert envoi == [("envoyer", "1", {"202": 100, "203": 50}, (3, 190, 15), 1, 4)]  # type de cible = celui de la planète de départ (1), pas 3 (lune)
    assert suivi["1"]["etat"] == "envoye" and abs(rg._attendu["4"] - (time.time() + 9 * H)) < 5
    assert any("Regroupement : G2-98 → G3-190 [3:190:15]" in l and "métal 50 000 000" in l and "arrivée prévue" in l for l in bf.journal)
    assert not rg.a_faire() and not rg.suspension["raison"]
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False) and len([a for a in actions if a[0] == "envoyer"]) == 1  # un seul envoi par vol


def test_regroupement_phase_1_trop_tard_refus_et_etats_incertains(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    contexte, actions = _preparer_regroupement(monkeypatch, {**PLANETES_REG, "2": _lu_planete("2", (6 * 10**7, 0, 0)), "3": _lu_planete("3", (6 * 10**7, 0, 0))})
    bf._vols["14"] = {"depuis": "11", "duree": H, "arrivee": int(time.time()) + H, "vitesse": 3}  # la banque arrive dans 1 h : 3 h 36 min au mieux
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False)
    assert {e["etat"] for e in rg._suivi["14"]["planetes"].values()} == {"abandon"} and not [a for a in actions if a[0] == "envoyer"]
    assert any("après la banque" in l for l in bf.journal) and not rg.a_faire()
    # Le jeu refuse l'envoi (vérification avant clic) : rien n'est parti, nouvel essai plus tard, pas de suspension.
    contexte, actions = _preparer_regroupement(monkeypatch, PLANETES_REG, refus="le bouton « Envoyer la flotte » n'est pas actif")
    bf._vols["14"] = {"depuis": "11", "duree": H, "arrivee": int(time.time()) + 20 * H, "vitesse": 3}
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False)
    assert rg._suivi["14"]["planetes"]["1"]["etat"] == "a_traiter" and not rg.suspension["raison"]
    assert any("rien n'est envoyé — le bouton" in l for l in bf.journal)
    # Les transporteurs sont encore là après l'envoi : état incertain, le regroupement se suspend (pas la banque).
    contexte, actions = _preparer_regroupement(monkeypatch, PLANETES_REG, apres={"1": PLANETES_REG["1"]})
    bf._vols["14"] = {"depuis": "11", "duree": H, "arrivee": int(time.time()) + 18 * H + 30, "vitesse": 3}
    asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert "encore sur la planète" in rg.suspension["raison"] and not bf.suspension["raison"] and rg.taches(bf.reglage()) == []
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, regroupement=REG)
    assert not rg.suspension["raison"]  # enregistrer les réglages lève la suspension du regroupement


def test_regroupement_eteint_ne_fait_rien(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    contexte, actions = _preparer_regroupement(monkeypatch, PLANETES_REG)
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, regroupement={**REG, "actif": False})
    bf._vols["14"] = {"depuis": "11", "duree": H, "arrivee": int(time.time()) + 20 * H, "vitesse": 3}
    bf._a_quai.add("14")
    assert rg.taches(bf.reglage()) == [] and not rg.a_faire() and rg.retient("14", bf.reglage()) == ""
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False) and not actions


def test_regroupement_retient_la_banque_a_quai_jusqu_au_temps_maximum(client, monkeypatch):
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    _preparer_regroupement(monkeypatch, PLANETES_REG)
    bf._a_quai.add("14")
    assert "regroupement des ressources en cours" in rg.retient("14", bf.reglage()) and "14" in rg._quai
    assert rg.retient("14", bf.reglage()) == rg.retient("14", bf.reglage())  # texte stable : une seule ligne de journal
    rg._quai["14"]["depuis"] = time.time() - 61 * 60  # plus d'une heure à quai
    assert rg.retient("14", bf.reglage()) == "" and rg._quai["14"]["libre"] and any("temps maximum à quai atteint" in l for l in bf.journal)
    bf._a_quai.discard("14")
    bf._a_quai.add("11")
    rg.retient("11", bf.reglage())
    assert "14" not in rg._quai  # la banque est repartie de la lune 14 : son suivi est oublié
    c_planete_inconnue = bf.reglage()
    assert rg.retient("12", c_planete_inconnue) != ""  # lune 12 connue (planète 2) : retenue
    rg.suspendre("test")
    assert rg.retient("11", bf.reglage()) == ""  # regroupement suspendu : la banque n'est jamais retenue


def test_regroupement_phase_2_monte_les_ressources_puis_libere_la_banque(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    gros = _lu_planete("4", (6 * 10**8, 0, 0))
    contexte, actions = _preparer_regroupement(monkeypatch, {**PLANETES_REG, "4": gros}, apres={"4": _lu_planete("4", (5 * 10**8, 0, 0), navires={"210": 3}, flottes=15)})
    bf._a_quai.add("14")
    assert rg.retient("14", bf.reglage()) != ""
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (1, False)
    envoi = [a for a in actions if a[0] == "envoyer"]
    assert envoi == [("envoyer", "4", {"202": 100, "203": 50}, (3, 190, 15), 3, 10)]  # planète → lune de la même planète, à 100 %
    entree = rg._quai["14"]
    assert entree["envois"] == 1 and time.time() < entree["arrivee_max"] <= time.time() + 41 and entree["retour"] > entree["arrivee_max"]
    assert any("(banque à quai)" in l and "envoi n° 1" in l for l in bf.journal)
    # Ressources montées (il reste 0,5 M < 1 M) mais le dernier envoi n'est pas encore arrivé : la banque attend encore.
    rg._quai["14"]["reveil"] = 0
    planetes_vides = {**PLANETES_REG, "4": _lu_planete("4", (5 * 10**5, 0, 0), navires={"210": 3})}
    contexte, actions = _preparer_regroupement(monkeypatch, planetes_vides)
    bf._a_quai.add("14")
    rg.retient("14", bf.reglage())
    rg._quai["14"].update(arrivee_max=time.time() + 30, envois=1)
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False) and not rg._quai["14"]["libre"]
    assert any("n'est pas encore arrivé sur la lune" in l for l in bf.journal)
    rg._quai["14"].update(arrivee_max=time.time() - 60, reveil=0)  # arrivé : la banque peut repartir
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, True)
    assert rg._quai["14"]["libre"] and rg.retient("14", bf.reglage()) == "" and any("moins que 1 millions" in l for l in bf.journal)
    assert not rg.taches(bf.reglage())  # une fois libre, plus rien à faire sur cette lune


def test_regroupement_phase_2_sans_transporteur_ou_ressources_en_route(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    sans = {**PLANETES_REG, "4": _lu_planete("4", (6 * 10**8, 0, 0), navires={"210": 3})}
    contexte, actions = _preparer_regroupement(monkeypatch, sans)
    bf._a_quai.add("14")
    rg.retient("14", bf.reglage())
    rg._attendu["4"] = time.time() + 120  # des ressources de la phase 1 arrivent encore sur la planète : on n'ouvre même pas la page
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False) and not actions
    assert any("arrivent encore sur G3-190" in l for l in bf.journal)
    rg._attendu["4"] = 0
    rg._quai["14"].update(reveil=0, retour=time.time() + 100)  # des transporteurs reviennent : on attend
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, False) and not rg._quai["14"]["libre"]
    rg._quai["14"].update(reveil=0, retour=0)  # plus aucun transporteur nulle part : la banque repart avec ce qu'elle a
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, True) and rg._quai["14"]["libre"]
    assert any("plus aucun transporteur" in l for l in bf.journal) and not [a for a in actions if a[0] == "envoyer"]
    # Planète illisible : on ne retient jamais la banque sur un doute.
    contexte, _ = _preparer_regroupement(monkeypatch, {**PLANETES_REG, "4": _lu_planete("4", (None, 0, 0))})
    bf._a_quai.add("14")
    rg.retient("14", bf.reglage())
    assert asyncio.run(rg.passage(contexte, "s1-fr.ogame.gameforge.com")) == (0, True)


def test_regroupement_la_banque_ne_repart_pas_tant_qu_elle_est_retenue(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, regroupement as rg

    lu14 = _lu_banque(cp="14", navires={"202": 10, "203": 20})
    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(navires={"202": 0}), "12": _lu_banque(cp="12", navires={"202": 0}), "14": lu14},
        apres={"14": _lu_banque(cp="14", navires={"202": 0, "203": 0})})
    for dico in (rg._quai, rg._suivi, rg._attendu):
        dico.clear()
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, regroupement=REG)
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 0  # arrivée à quai : retenue
    assert not [a for a in actions if a[0] == "envoyer"] and "14" in bf._a_quai
    assert any("elle attend — regroupement des ressources en cours" in l for l in bf.journal)
    asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com"))
    assert sum("elle attend" in l for l in bf.journal) == 1 and not [a for a in actions if a[0] == "envoyer"]
    rg._quai["14"]["libre"] = True  # le regroupement a fini : la banque repart comme d'habitude
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1
    assert [a[1] for a in actions if a[0] == "envoyer"] == ["14"] and "14" not in bf._a_quai
    # Regroupement éteint : la banque repart tout de suite comme avant.
    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(navires={"202": 0}), "12": _lu_banque(cp="12", navires={"202": 0}), "14": lu14},
        apres={"14": _lu_banque(cp="14", navires={"202": 0, "203": 0})})
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, regroupement={**REG, "actif": False})
    assert asyncio.run(bf.passage(contexte, "s1-fr.ogame.gameforge.com")) == 1


def test_regroupement_cherche_la_banque_arrivee_et_le_depart_d_urgence_ne_l_attend_pas(client, monkeypatch):
    import inspect
    import time
    from bogam import banque_flotte as bf, regroupement as rg

    _preparer_regroupement(monkeypatch, PLANETES_REG)
    maintenant = time.time()
    bf._vols["14"] = {"depuis": "11", "duree": H, "arrivee": int(maintenant) - 120, "vitesse": 3}
    assert rg.arrivees_a_verifier(bf.reglage(), maintenant) == ["14"] and rg.a_faire()
    rg.noter_verification(["14"])
    assert rg.arrivees_a_verifier(bf.reglage()) == []  # pas plus d'une recherche par minute
    assert rg.arrivees_a_verifier(bf.reglage(), maintenant + 120) == ["14"]
    bf._a_quai.add("14")
    assert rg.arrivees_a_verifier(bf.reglage(), maintenant + 120) == []  # déjà vue à quai
    bf._a_quai.clear()
    bf._vols["14"]["arrivee"] = int(maintenant) + 600
    assert rg.arrivees_a_verifier(bf.reglage()) == []  # pas encore arrivée
    # L'attaque est prioritaire : ni le départ d'urgence ni la surveillance ne passent par le regroupement.
    assert "regroupement" not in inspect.getsource(bf.surveiller) and "retient" not in inspect.getsource(bf._renvoyer)


# --- Banque flotte : dépense des ressources pour les constructions (GRAZI-94) -------------------------------------------

DEP = {"actif": True, "attente_max": 30, "marges": {"4": 10}}
HOTE = "s1-fr.ogame.gameforge.com"


def _json_cout(niveau, metal, cristal, deuterium=0, insuffisant=("metal",), extra=""):
    """Réponse de `technologydetails` : mise en page OBSERVÉE le 29/11/2026 (bloc `div.costs`, `li.resource.<nom>` avec `data-value`)."""
    def li(nom, valeur):
        flag = " insufficient" if nom in insuffisant else ""
        return (f'<li class="resource {nom} icon{flag} tooltip js_hideTipOnMobile"\n                                    data-value="{valeur}"\n'
                f'                                    aria-label="x"\n                                    title="x"\n                                >\n                                    1Md\n                                </li>')
    corps = li("metal", metal) + li("crystal", cristal) + (li("deuterium", deuterium) if deuterium else "") + extra
    html = (f'<div class="costs">\n<p>Nécessaire pour le niveau {niveau} :</p>\n<ul class="ipiHintable" data-ipi-hint="">{corps}</ul>\n</div>\n<button class="upgrade" disabled>')
    return json.dumps({"content": {"technologydetails": html}})


def test_depense_lecture_du_cout_comme_dans_le_jeu():
    from bogam import depense as dp

    couts, motif = dp.lire_couts(_json_cout(48, 11335493337, 2833873334), 48)
    assert motif == "" and couts == {"metal": 11335493337, "crystal": 2833873334, "deuterium": 0, "insuffisant": ["metal"]}
    couts, _ = dp.lire_couts(_json_cout(5, 100, 50, 25, insuffisant=("metal", "deuterium"), extra='<li class="resource energy icon" data-value="30">x</li>'), 5)
    assert couts["deuterium"] == 25 and couts["insuffisant"] == ["metal", "deuterium"]  # l'énergie n'est pas un coût à transporter
    assert "niveau annoncé" in dp.lire_couts(_json_cout(49, 1, 1), 48)[1] and "niveau annoncé" in dp.lire_couts(_json_cout(48, 1, 1), None)[1]
    assert "ne se transporte pas" in dp.lire_couts(_json_cout(5, 1, 1, extra='<li class="resource population icon" data-value="9">x</li>'), 5)[1]
    for abime in (None, "", "pas du json", json.dumps({"content": {}}), json.dumps({"content": {"technologydetails": "<div>rien</div>"}})):
        assert dp.lire_couts(abime, 5)[0] is None


def test_depense_besoin_marge_et_choix_des_vaisseaux():
    from bogam import banque_flotte as bf, depense as dp

    couts = [{"metal": 1000, "crystal": 500, "deuterium": 0}]
    assert dp.calculer_besoin(couts, {"metal": 400, "crystal": 600, "deuterium": 5}, 10) == {"metal": 660}  # manque 600 + 10 % ; le cristal suffit : rien
    assert dp.calculer_besoin(couts, {"metal": 400, "crystal": 100, "deuterium": 0}, 0) == {"metal": 600, "crystal": 400}
    assert dp.calculer_besoin(couts + [{"metal": 300, "crystal": 0, "deuterium": 0}], {"metal": 1300, "crystal": 500}, 50) == {}  # les deux files réunies : assez
    assert dp.calculer_besoin(couts, {"metal": 1000, "crystal": 500}, 10) == {}
    lu = _lu_banque(cp="14", navires={"202": 1000, "203": 100, "210": 5}, capacites={"202": 10000, "203": 100000, "210": 5},
                    ressources={"metal": 10**9, "crystal": 10**9, "deuterium": 10**9})
    assert dp.choisir_vaisseaux(lu, "14", ["202", "203"], 250000) == ({"203": 3}, "")  # le plus gros porteur d'abord : 252 500 de capacité voulue
    plan, _ = dp.choisir_vaisseaux(lu, "14", ["202", "203"], 10_500_000)
    assert plan == {"203": 100, "202": 61}  # 100 GT portent 10 M : il en faut un peu plus (+ 1 % de capacité) avec le petit transporteur
    assert sum(lu["capacites"][i] * n for i, n in plan.items()) >= 10_500_000 * 1.01
    plan, motif = dp.choisir_vaisseaux(lu, "14", ["202", "203"], 10**9)
    assert plan == {} and "ne portent pas" in motif
    assert dp.choisir_vaisseaux(lu, "14", ["210"], 1000)[0] == {} and dp.choisir_vaisseaux(lu, "14", ["202"], 100)[0] == {"202": 1}  # 210 : capacité trop faible
    assert dp.choisir_vaisseaux(_lu_banque(cp="14", navires={"202": 5}), "14", ["202"], 10)[0] == {}  # capacités illisibles : rien
    assert dp.choisir_vaisseaux(lu, "11", ["202"], 10)[0] == {}  # la page lue n'est pas celle de la lune
    assert dp.lune_suffit(lu, {"metal": 10**9}) == "" and "pas assez de cristal" in dp.lune_suffit(lu, {"crystal": 10**9 + 1}) and "?" in dp.lune_suffit({}, {"metal": 1})
    assert bf.marge_de({"marges": {"4": 25}}, "4") == 25 and bf.marge_de({"marges": {}}, "4") == bf.MARGE_DEFAUT


def test_depense_construction_a_financer():
    from bogam import construction as c

    bat = lambda i, niveau, statut="disabled", bouton=False: {"id": i, "nom": f"B{i}", "niveau": niveau, "statut": statut, "bouton": bouton}
    libre = {"batiments": "libre"}
    objectifs = {"1": 50, "2": 10}
    assert c.a_financer([bat("1", 47), bat("2", 5)], objectifs, ["1", "2"], libre, "batiments")[0]["id"] == "1"  # le premier de l'ordre
    assert c.a_financer([bat("1", 50), bat("2", 5)], objectifs, ["1", "2"], libre, "batiments")[0]["id"] == "2"  # le premier est à son objectif
    b, raison = c.a_financer([bat("1", 47), bat("2", 5, "on", True)], objectifs, ["1", "2"], libre, "batiments")
    assert b is None and "Constructions s'en charge" in raison  # un bâtiment se lance sans aide
    assert c.a_financer([bat("1", 47)], objectifs, ["1"], {"batiments": "occupee"}, "batiments")[0] is None
    assert c.a_financer([bat("1", 47)], objectifs, ["1"], {"batiments": "inconnue"}, "batiments")[0] is None
    assert c.a_financer([bat("1", 50), bat("2", 10)], objectifs, ["1", "2"], libre, "batiments") == (None, "objectifs atteints")


def test_depense_reglages_validation_et_page(client):
    from bogam import banque_flotte as bf, construction as c, reglages

    cl, _, _ = client
    c.enregistrer_catalogue(CATALOGUE_LUNES)
    for mauvais in ({"attente_max": 0}, {"attente_max": None}, {"attente_max": 10**6}, {"attente_max": True}, {"marges": {"4": -1}}, {"marges": {"4": 101}}, {"marges": {"4": "x"}}):
        with pytest.raises(reglages.ErreurReglages):
            bf.enregistrer(["11", "12"], ["202"], False, depense={**DEP, **mauvais})
    assert bf.reglage()["depense"]["actif"] is False  # rien n'a été écrit
    bf.enregistrer(["11", "12"], ["202"], False, depense={"actif": True, "attente_max": 45, "marges": {"1": 0, "4": 25}})
    assert bf.reglage()["depense"] == {"actif": True, "attente_max": 45, "marges": {"1": 0, "4": 25}}
    bf.enregistrer(["11", "12"], ["202"], False)  # sans dépense : celle du fichier est gardée
    assert bf.reglage()["depense"]["attente_max"] == 45
    reglages._ecrire_fichier(bf.FICHIER, {**reglages._lire_fichier(bf.FICHIER), "depense": {"actif": "oui", "attente_max": -2, "marges": {"4": 500, "1": 5, "x": 3}}})
    assert bf.reglage()["depense"] == {"actif": False, "attente_max": 30, "marges": {"1": 5}}  # abîmé : défauts, marges invalides ignorées
    page = cl.get("/reglages?section=banque_flotte").text
    for champ in ("depense_actif", "depense_attente_max", "depense_marge_1", "depense_marge_2", "depense_marge_4"):
        assert f'name="{champ}"' in page
    assert 'name="depense_marge_3"' not in page  # la planète sans lune n'a pas de marge à régler
    base = {"lune": ["11", "14"], "navire": ["202"]}
    ok = cl.post("/reglages/banque_flotte", data={**base, "depense_actif": "1", "depense_attente_max": "40", "depense_marge_1": "5", "depense_marge_2": "", "depense_marge_4": "20"},
                 follow_redirects=False)
    assert ok.status_code == 400  # une marge vide n'est pas un nombre : refus, rien n'est enregistré
    ok = cl.post("/reglages/banque_flotte", data={**base, "depense_actif": "1", "depense_attente_max": "40", "depense_marge_1": "5", "depense_marge_2": "15", "depense_marge_4": "20"},
                 follow_redirects=False)
    assert ok.status_code == 303 and bf.reglage()["depense"] == {"actif": True, "attente_max": 40, "marges": {"1": 5, "2": 15, "4": 20}}
    page = cl.get("/reglages?section=banque_flotte").text
    assert 'name="depense_attente_max" min="1" step="1" value="40"' in page and 'name="depense_actif" value="1" checked' in page
    assert 'name="depense_marge_4" min="0" max="100" step="1" value="20"' in page
    for mauvais in ({"depense_attente_max": "abc"}, {"depense_marge_4": "-5"}, {"depense_marge_4": "101"}, {"depense_attente_max": "0"}):
        refus = cl.post("/reglages/banque_flotte", data={**base, **mauvais})
        assert refus.status_code == 400 and "Dépense" in refus.text and "Rien n'a été enregistré" in refus.text
    assert bf.reglage()["depense"]["attente_max"] == 40


def test_depense_conforme_exige_le_chargement_exact():
    from bogam import regroupement as rg

    base = {"navires": {"203": 3}, "cible": {"galaxy": 3, "system": 190, "position": 15, "type": 1}, "mission": 3, "vitesse": 10, "duree": 40,
            "chargement": {"metal": 660, "crystal": 0, "deuterium": 0}, "envoi_possible": True}
    voulu = {"metal": 660, "crystal": 0, "deuterium": 0}
    assert rg.conforme(base, {"203": 3}, (3, 190, 15), 1, 10, None, voulu) == ""
    assert "chargement saisi" in rg.conforme({**base, "chargement": {"metal": 659, "crystal": 0, "deuterium": 0}}, {"203": 3}, (3, 190, 15), 1, 10, None, voulu)
    assert "chargement saisi" in rg.conforme({**base, "chargement": {"metal": 660, "crystal": 5, "deuterium": 0}}, {"203": 3}, (3, 190, 15), 1, 10, None, voulu)
    assert "chargement saisi" in rg.conforme({**base, "chargement": {"metal": None, "crystal": 5, "deuterium": 0}}, {"203": 3}, (3, 190, 15), 1, 10, None, voulu)
    assert rg.conforme({**base, "chargement": {"metal": 0, "crystal": 0, "deuterium": 0}}, {"203": 3}, (3, 190, 15), 1, 10, None, {"metal": 0, "crystal": 0, "deuterium": 0}) != ""


CATALOGUE_DEPENSE = [
    {"cp": "1", "nom": "G2-98", "coord": "[2:98:15]", "lune": "11", "batiments": []},
    {"cp": "2", "nom": "Colonie", "coord": "[2:179:15]", "lune": "12", "batiments": []},
    {"cp": "4", "nom": "G3-190", "coord": "[3:190:15]", "lune": "14", "batiments": [
        {"id": "1", "nom": "Mine de métal", "page": "supplies", "niveau": 47}, {"id": "22", "nom": "Hangar de métal", "page": "supplies", "niveau": 30}]},
]


def _preparer_depense(monkeypatch, ressources_planete=(400, 600, 5), ressources_lune=(10**9, 10**9, 10**9), batiments=None, files=None, cout=None,
                      navires_lune=None, retour_apres=None, refus=None, objectifs=True):
    """Constructions : planète 4 (lune 14) vise la Mine de métal niveau 50 ; la banque est à quai sur la lune 14.
    Faux jeu : pages Constructions, coût (technologydetails), pages Flotte de la planète et de la lune, `envoyer` et `construction.passage`."""
    from bogam import banque_flotte as bf, construction as c, depense as dp, planning, regroupement as rg

    bf.journal.clear(); bf._derniere_decision.clear(); bf.lever_suspension(); rg.lever_suspension(); dp.lever_suspension()
    for dico in (rg._suivi, rg._quai, rg._attendu, rg._verifie, bf._vols, dp._quai):
        dico.clear()
    bf._a_quai.clear()
    c.enregistrer_catalogue(CATALOGUE_DEPENSE)
    c.enregistrer_objectifs(True, {"niveau-4-1": "50"} if objectifs else {})
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, depense=DEP)
    contexte = _ContexteDecouverte()
    actions, etat = [], {"envoye": False}
    batiments = batiments if batiments is not None else [{"id": "1", "nom": "Mine de métal", "niveau": 47, "statut": "disabled", "bouton": False}]
    cout = cout if cout is not None else _json_cout(48, 1000, 500)
    navires = navires_lune if navires_lune is not None else {"202": 1000, "203": 100, "210": 5}

    async def lire_page(page):
        actions.append(("page_batiments", page.adresses[-1].split("component=")[1].split("&")[0]))
        return {"batiments": batiments, "files": files or {"batiments": "libre", "vie": "libre"}}

    async def evaluer(page, script, argument=None):
        actions.append(("cout", argument))
        return cout

    async def lire_etat(page):
        cp = page.adresses[-1].split("cp=")[-1]
        actions.append(("lire", cp))
        if cp == "4":
            return _lu_planete("4", ressources_planete, navires={})
        lu = _lu_banque(cp="14", navires=dict(navires), capacites={"202": 10000, "203": 100000, "210": 5},
                        ressources={"metal": ressources_lune[0], "crystal": ressources_lune[1], "deuterium": ressources_lune[2]})
        if etat["envoye"] and retour_apres is not False:
            lu["navires"] = {i: n - (etat["plan"].get(i, 0) if etat["retour"] is None else 0) for i, n in lu["navires"].items()}
            if etat["retour"] is not None:
                lu["navires"] = dict(retour_apres or navires)
        return lu

    async def envoyer(page, plan, coord, type_cible, choisir, arrivee=None, charger=None):
        if refus:
            raise bf.EnvoiRefuse(refus)
        pas = choisir({10: 40})
        actions.append(("envoyer", dict(plan), coord, type_cible, pas, charger))
        etat.update(envoye=True, plan=dict(plan), retour=None)
        return {"chargement": dict(charger), "vitesse": pas, "duree": 40}

    async def passage_constructions(contexte_, hote, seulement=None):
        actions.append(("constructions", seulement))
        return 1

    async def sans_pause(*_, **__): pass

    monkeypatch.setattr(c, "lire_page", lire_page)
    monkeypatch.setattr(c, "_evaluer", evaluer)
    monkeypatch.setattr(c, "passage", passage_constructions)
    monkeypatch.setattr(rg, "lire_etat", lire_etat)
    monkeypatch.setattr(rg, "envoyer", envoyer)
    monkeypatch.setattr(rg.humain, "pause", sans_pause)
    monkeypatch.setattr(dp.humain, "pause", sans_pause)
    monkeypatch.setattr(planning, "en_marche", lambda: True)
    return contexte, actions, etat


def test_depense_cycle_complet_envoi_constructions_retour_et_depart(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, depense as dp, regroupement as rg

    contexte, actions, etat = _preparer_depense(monkeypatch)
    bf._a_quai.add("14")
    assert "dépense de ressources" in dp.retient("14", bf.reglage()) and dp.occupe("14")
    assert asyncio.run(dp.passage(contexte, HOTE)) == (1, False), bf.journal
    envoi = [a for a in actions if a[0] == "envoyer"]
    # Coût 1000 métal / 500 cristal ; la planète a 400 / 600 / 5 : il manque 600 de métal, +10 % = 660 ; 3 grands transporteurs (3 × 100 000 ≥ 666,6).
    assert envoi == [("envoyer", {"203": 1}, (3, 190, 15), 1, 10, {"metal": 660, "crystal": 0, "deuterium": 0})]
    assert ("cout", "1") in actions and ("page_batiments", "supplies") in actions and ("lire", "4") in actions
    entree = dp._quai["14"]
    assert entree["etat"] == "envoye" and entree["avant"] == {"203": 100} and time.time() < entree["arrivee"] <= time.time() + 41 and entree["retour"] > entree["arrivee"]
    assert any("Dépense : Lune de G3-190 → G3-190" in l and "métal 660" in l and "marge 10 %" in l and "Mine de métal (niveau 48)" in l for l in bf.journal)
    assert "dépense de ressources" in dp.retient("14", bf.reglage()) and dp.occupe("14")  # la banque attend
    # Le regroupement ne remonte pas ce qui vient d'être envoyé.
    assert dp.taches(bf.reglage()) == []  # l'arrivée n'est pas encore là : rien à regarder
    entree["reveil"] = 0  # on avance l'horloge : les ressources sont arrivées
    avant_appels = len(actions)
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, False)
    assert [a for a in actions[avant_appels:] if a[0] == "constructions"] == [("constructions", {"4"})]  # Constructions lance tout de suite pour CETTE planète
    assert entree["etat"] == "retour" and any("Constructions a lancé 1 construction(s)" in l for l in bf.journal)
    # Les vaisseaux ne sont pas encore revenus (heure de retour dans le futur) : la banque attend.
    assert dp.retient("14", bf.reglage()) != "" and dp.occupe("14")
    entree.update(retour=time.time() - 60, reveil=0)
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, False) and entree["etat"] == "retour"  # heure passée mais la lune n'a pas encore ses vaisseaux
    assert any("pas encore tous revenus" in l for l in bf.journal)
    etat["retour"] = True  # ils sont revenus
    entree["reveil"] = 0
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, True) and entree["etat"] == "fini"
    assert dp.retient("14", bf.reglage()) == "" and not dp.occupe("14") and dp.taches(bf.reglage()) == []
    assert any("les vaisseaux sont revenus, la banque peut repartir" in l for l in bf.journal)


def test_depense_rien_envoye_si_la_lune_ne_suffit_pas_ou_si_rien_ne_manque(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, depense as dp

    for kwargs, texte in (
        ({"ressources_lune": (500, 10**9, 10**9)}, "la lune n'a pas assez de métal"),  # il faut 660 et la lune a 500
        ({"navires_lune": {"202": 1}}, "ne portent pas"),  # 1 petit transporteur (10 000) porte les 660 : l'envoi a lieu (cas voulu, vérifié plus bas)
        ({"ressources_planete": (5000, 5000, 5000)}, "assez de ressources pour Mine de métal"),
        ({"batiments": [{"id": "1", "nom": "Mine de métal", "niveau": 47, "statut": "on", "bouton": True}]}, "aucune construction ne manque de ressources"),
        ({"files": {"batiments": "occupee", "vie": "libre"}}, "une construction est déjà en cours"),
        ({"cout": _json_cout(49, 1000, 500)}, "niveau annoncé"),
    ):
        contexte, actions, _ = _preparer_depense(monkeypatch, **kwargs)
        bf._a_quai.add("14")
        dp.retient("14", bf.reglage())
        resultat = asyncio.run(dp.passage(contexte, HOTE))
        if "ne portent pas" in texte:
            assert resultat == (1, False)  # 1 petit transporteur (10 000) suffit pour 660 : cas voulu
            continue
        assert resultat == (0, True) and not [a for a in actions if a[0] == "envoyer"], texte
        assert any(texte in l for l in bf.journal), (texte, bf.journal)
        assert dp.retient("14", bf.reglage()) == ""  # la banque n'est plus retenue
    # Capacité insuffisante : les vaisseaux présents ne portent pas le montant.
    contexte, actions, _ = _preparer_depense(monkeypatch, cout=_json_cout(48, 10**9, 500), navires_lune={"202": 3}, ressources_planete=(0, 600, 5),
                                           ressources_lune=(10**11, 10**11, 10**11))
    bf._a_quai.add("14")
    dp.retient("14", bf.reglage())
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, True) and not [a for a in actions if a[0] == "envoyer"]
    assert any("ne portent pas" in l and "rien n'est envoyé" in l for l in bf.journal)


def test_depense_ne_retient_pas_la_banque_si_eteinte_suspendue_ou_sans_objectif(client, monkeypatch):
    import time
    from bogam import banque_flotte as bf, depense as dp

    _preparer_depense(monkeypatch)
    bf._a_quai.add("14")
    assert dp.retient("14", bf.reglage()) != ""
    dp.suspendre("test")
    assert dp.retient("14", bf.reglage()) == "" and not dp.occupe("14")
    dp.lever_suspension()
    _preparer_depense(monkeypatch, objectifs=False)  # Constructions sans objectif pour la planète
    bf._a_quai.add("14")
    assert dp.retient("14", bf.reglage()) == ""
    _preparer_depense(monkeypatch)
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, depense={**DEP, "actif": False})  # dépense éteinte
    bf._a_quai.add("14")
    assert dp.retient("14", bf.reglage()) == "" and dp.taches(bf.reglage()) == []
    _preparer_depense(monkeypatch)
    bf._a_quai.add("14")
    assert dp.retient("12", bf.reglage()) == ""  # lune 12 : sa planète n'a aucun objectif
    assert dp.retient("14", bf.reglage()) != ""
    dp._quai["14"]["depuis"] = time.time() - 31 * 60  # attente maximale (30 min) dépassée
    assert dp.retient("14", bf.reglage()) == "" and dp._quai["14"]["etat"] == "fini" and any("attente maximale atteinte" in l for l in bf.journal)
    bf._a_quai.discard("14")
    bf._a_quai.add("11")
    dp.retient("11", bf.reglage())
    assert "14" not in dp._quai  # la banque est repartie de la lune 14 : son suivi est oublié


def test_depense_attente_maximale_pendant_le_retour_et_envoi_refuse(client, monkeypatch):
    import asyncio
    import time
    from bogam import banque_flotte as bf, depense as dp

    contexte, actions, etat = _preparer_depense(monkeypatch)
    bf._a_quai.add("14")
    dp.retient("14", bf.reglage())
    asyncio.run(dp.passage(contexte, HOTE))
    entree = dp._quai["14"]
    entree.update(etat="retour", reveil=0, depuis=time.time() - 31 * 60)  # les vaisseaux ne reviennent pas : l'attente maximale libère la banque
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, True) and entree["etat"] == "fini"
    assert any("attente maximale atteinte (30 min)" in l for l in bf.journal)
    # Envoi refusé par les vérifications : rien ne part, la banque attend puis réessaie, jusqu'à l'attente maximale.
    contexte, actions, _ = _preparer_depense(monkeypatch, refus="la mission Transporter n'est pas proposée")
    bf._a_quai.add("14")
    dp.retient("14", bf.reglage())
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, False) and dp._quai["14"]["etat"] == "regarder" and dp._quai["14"]["reveil"] > time.time()
    assert any("envoi refusé (la mission Transporter" in l for l in bf.journal)
    dp._quai["14"]["reveil"] = 0
    asyncio.run(dp.passage(contexte, HOTE))
    assert sum("envoi refusé" in l for l in bf.journal) == 1  # la même raison n'est notée qu'une fois


def test_depense_etat_incertain_apres_l_envoi_suspend_la_depense_seulement(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, depense as dp

    contexte, actions, etat = _preparer_depense(monkeypatch)
    from bogam import regroupement as rg

    async def lire_inchange(page):
        cp = page.adresses[-1].split("cp=")[-1]
        return _lu_planete("4", (400, 600, 5), navires={}) if cp == "4" else _lu_banque(
            cp="14", navires={"202": 1000, "203": 100}, capacites={"202": 10000, "203": 100000},
            ressources={"metal": 10**9, "crystal": 10**9, "deuterium": 10**9})

    monkeypatch.setattr(rg, "lire_etat", lire_inchange)  # après l'envoi, les vaisseaux sont encore là et le nombre de flottes n'a pas bougé
    bf._a_quai.add("14")
    dp.retient("14", bf.reglage())
    assert asyncio.run(dp.passage(contexte, HOTE)) == (0, False)
    assert "vaisseaux de la banque sont encore sur la lune" in dp.suspension["raison"] and not bf.suspension["raison"] and not rg.suspension["raison"]
    assert dp.retient("14", bf.reglage()) == "" and dp.taches(bf.reglage()) == []  # suspendue : la banque n'est plus retenue
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, depense=DEP)
    assert dp.suspension["raison"] == ""  # enregistrer les réglages lève la suspension


def test_depense_la_banque_est_retenue_et_le_regroupement_attend(client, monkeypatch):
    import asyncio
    from bogam import banque_flotte as bf, depense as dp, regroupement as rg

    lu14 = _lu_banque(cp="14", navires={"202": 10, "203": 20})
    contexte, actions = _preparer_banque(
        monkeypatch, {"11": _lu_banque(navires={"202": 0}), "12": _lu_banque(cp="12", navires={"202": 0}), "14": lu14},
        apres={"14": _lu_banque(cp="14", navires={"202": 0, "203": 0})})
    from bogam import construction as c
    c.enregistrer_catalogue(CATALOGUE_DEPENSE)
    c.enregistrer_objectifs(True, {"niveau-4-1": "50"})
    for dico in (rg._quai, rg._suivi, rg._attendu, dp._quai):
        dico.clear()
    dp.lever_suspension(); rg.lever_suspension()
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, regroupement={**REG, "actif": True}, depense=DEP)
    assert asyncio.run(bf.passage(contexte, HOTE)) == 0  # arrivée à quai : retenue
    assert not [a for a in actions if a[0] == "envoyer"] and "14" in bf._a_quai
    assert any("elle attend — regroupement des ressources en cours (temps maximum à quai : 60 min) ; dépense de ressources" in l for l in bf.journal)
    rg._quai["14"]["libre"] = False
    assert dp.occupe("14")
    # Le regroupement n'ouvre même pas la page de la planète tant que la dépense est en cours.
    contexte2 = _ContexteDecouverte()
    assert asyncio.run(rg.passage(contexte2, HOTE)) == (0, False) and not [a for a in contexte2.page.adresses if "cp=4" in a]
    assert any("la dépense de ressources pour une construction est en cours" in l for l in bf.journal)
    dp._quai["14"]["etat"] = "fini"  # dépense terminée ; regroupement libéré aussi : la banque repart comme d'habitude
    rg._quai["14"]["libre"] = True
    assert asyncio.run(bf.passage(contexte, HOTE)) == 1 and "14" not in bf._a_quai


def test_depense_cherche_la_banque_arrivee_meme_sans_regroupement(client, monkeypatch):
    import time
    from bogam import banque_flotte as bf, depense as dp, regroupement as rg

    _preparer_depense(monkeypatch)
    maintenant = time.time()
    bf._vols["14"] = {"depuis": "11", "duree": 3600, "arrivee": int(maintenant) - 120, "vitesse": 3}
    rg._verifie.clear()
    assert bf.reglage()["regroupement"]["actif"] is False
    assert rg.arrivees_a_verifier(bf.reglage(), maintenant) == ["14"]  # la dépense seule suffit à chercher la banque arrivée
    dp.suspendre("test")
    assert rg.arrivees_a_verifier(bf.reglage(), maintenant) == []
    dp.lever_suspension()
    bf.enregistrer(["11", "12", "14"], ["202", "203"], False, depense={**DEP, "actif": False})
    assert rg.arrivees_a_verifier(bf.reglage(), maintenant) == []
