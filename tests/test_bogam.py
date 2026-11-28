import os
import stat

import pytest
from fastapi.testclient import TestClient


MDP = "mot-de-passe-test"


@pytest.fixture()
def client(tmp_path, monkeypatch):
    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    from bogam import app as appli

    appli.statut.update(etat="inconnu", message="Pas encore de tentative de connexion.")
    appli.acces._echecs.clear()
    c = TestClient(appli.app)
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})  # choisit le mot de passe et se connecte
    return c, appli, tmp_path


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
    assert 'name="lobby_url"' in page and 'name="alias"' in page
    assert "https://lobby.ogame.gameforge.com/fr_FR/" in page and 'value="Principal"' in page
    assert "<textarea" not in page  # plus d'éditeur JSON


def test_reglages_enregistrement_valide(client):
    c, _, dossier = client
    r = c.post("/reglages/general", data={"lobby_url": " https://exemple.test/fr/ "}, follow_redirects=False)
    assert r.status_code == 303
    assert _json(dossier, "reglages.json")["lobby_url"] == "https://exemple.test/fr/"
    assert stat.S_IMODE(os.stat(dossier / "reglages" / "reglages.json").st_mode) == 0o600
    page = c.get("/reglages?ok=enregistre").text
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


# --- Mot de passe de l'interface ------------------------------------------------------------


@pytest.fixture()
def neuf(tmp_path, monkeypatch):
    """Interface toute neuve : aucun mot de passe choisi, aucune connexion."""
    monkeypatch.setenv("BOGAM_DATA_DIR", str(tmp_path))
    from bogam import app as appli

    appli.acces._echecs.clear()
    return TestClient(appli.app), appli, tmp_path


def test_acces_sans_mot_de_passe_tout_renvoie_vers_la_page_d_acces(neuf):
    c, _, _ = neuf
    for chemin in ("/", "/ecran", "/reglages"):
        r = c.get(chemin, follow_redirects=False)
        assert r.status_code == 303 and r.headers["location"] == "/acces"
    page = c.get("/acces").text
    assert "Choisir un mot de passe" in page and 'name="confirmation"' in page


def test_acces_premiere_visite_choisit_le_mot_de_passe_et_connecte(neuf):
    c, _, dossier = neuf
    r = c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP}, follow_redirects=False)
    assert r.status_code == 303 and "bogam_acces" in r.headers["set-cookie"]
    assert "httponly" in r.headers["set-cookie"].lower()
    assert c.get("/reglages", follow_redirects=False).status_code == 200
    fichier = dossier / "acces.json"
    assert stat.S_IMODE(os.stat(fichier).st_mode) == 0o600
    assert MDP not in fichier.read_text(encoding="utf-8")  # jamais en clair


def test_acces_choix_refuse_si_trop_court_ou_different(neuf):
    c, _, dossier = neuf
    assert c.post("/acces", data={"mot_de_passe": "court", "confirmation": "court"}).status_code == 400
    r = c.post("/acces", data={"mot_de_passe": MDP, "confirmation": "autre-chose"})
    assert r.status_code == 400 and "pas identiques" in r.text
    assert not (dossier / "acces.json").exists()


def test_acces_mauvais_mot_de_passe_puis_bon(neuf):
    c, _, _ = neuf
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})
    c.post("/acces/deconnexion")
    assert c.get("/", follow_redirects=False).status_code == 303
    r = c.post("/acces", data={"mot_de_passe": "faux-faux-faux"})
    assert r.status_code == 401 and "incorrect" in r.text
    assert c.get("/", follow_redirects=False).status_code == 303
    assert c.post("/acces", data={"mot_de_passe": MDP}, follow_redirects=False).status_code == 303
    assert c.get("/", follow_redirects=False).status_code == 200


def test_acces_limite_les_essais(neuf):
    c, _, _ = neuf
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})
    c.post("/acces/deconnexion")
    for _ in range(5):
        assert c.post("/acces", data={"mot_de_passe": "faux-faux-faux"}).status_code == 401
    r = c.post("/acces", data={"mot_de_passe": MDP})  # même le bon est refusé pendant l'attente
    assert r.status_code == 429 and "Réessayez dans" in r.text


def test_acces_cookie_falsifie_ou_expire_refuse(neuf):
    import time
    c, appli, _ = neuf
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})
    bon = c.cookies.get("bogam_acces")
    c.cookies.clear()
    for faux in ("n.importe.quoi", bon[:-1] + ("0" if bon[-1] != "0" else "1"), ""):
        c.cookies.set("bogam_acces", faux)
        assert c.get("/", follow_redirects=False).status_code == 303
    cle = appli.acces._lire()["cle"]
    corps = f"{int(time.time()) - 10}.abcd"
    c.cookies.set("bogam_acces", f"{corps}.{appli.acces._signature(cle, corps)}")  # signé mais expiré
    assert c.get("/", follow_redirects=False).status_code == 303


def test_acces_changer_le_mot_de_passe_coupe_les_anciennes_sessions(neuf):
    c, appli, _ = neuf
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})
    ancien = c.cookies.get("bogam_acces")
    r = c.post("/acces/changer", data={"actuel": "faux-faux-faux", "nouveau": "nouveau-mdp-1", "confirmation": "nouveau-mdp-1"})
    assert r.status_code == 400 and "actuel est incorrect" in r.text
    r = c.post("/acces/changer", data={"actuel": MDP, "nouveau": "court", "confirmation": "court"})
    assert r.status_code == 400 and "au moins 8" in r.text
    r = c.post("/acces/changer", data={"actuel": MDP, "nouveau": "nouveau-mdp-1", "confirmation": "nouveau-mdp-1"},
               follow_redirects=False)
    assert r.status_code == 303
    assert c.get("/reglages", follow_redirects=False).status_code == 200  # la session en cours reste valable
    c.cookies.clear()
    c.cookies.set("bogam_acces", ancien)
    assert c.get("/reglages", follow_redirects=False).status_code == 303  # l'ancienne est coupée
    assert not appli.acces.verifier(MDP) and appli.acces.verifier("nouveau-mdp-1")


def test_acces_le_flux_ecran_exige_la_connexion(neuf):
    from starlette.websockets import WebSocketDisconnect
    c, _, _ = neuf
    with pytest.raises(WebSocketDisconnect):
        with c.websocket_connect("/ecran/flux"):
            pass


def test_acces_la_page_de_reglages_propose_de_changer_le_mot_de_passe(client):
    c, _, _ = client
    page = c.get("/reglages").text
    assert "Mot de passe de l'interface" in page and 'action="/acces/changer"' in page
    assert MDP not in page


def test_deconnexion_efface_vraiment_le_cookie(neuf):
    c, _, _ = neuf
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})
    assert c.get("/reglages", follow_redirects=False).status_code == 200
    r = c.post("/acces/deconnexion", follow_redirects=False)
    assert r.status_code == 303 and r.headers["location"] == "/acces"
    cookie = r.headers["set-cookie"].lower()
    assert "bogam_acces=" in cookie and "max-age=0" in cookie  # le navigateur doit l'effacer
    assert c.cookies.get("bogam_acces") is None
    assert c.get("/reglages", follow_redirects=False).status_code == 303


def test_deconnexion_efface_aussi_un_cookie_perime(neuf):
    c, _, _ = neuf
    c.post("/acces", data={"mot_de_passe": MDP, "confirmation": MDP})
    c.cookies.clear()
    c.cookies.set("bogam_acces", "perime.ou.faux", domain="testserver", path="/")
    r = c.post("/acces/deconnexion", follow_redirects=False)
    assert r.status_code == 303 and "max-age=0" in r.headers["set-cookie"].lower()
