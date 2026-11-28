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
    monkeypatch.setattr(module, "INTERVALLE_LANCEMENT", 0.01)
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
