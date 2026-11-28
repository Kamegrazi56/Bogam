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


# --- Réglages JSON ---------------------------------------------------------------------


def test_reglages_fichiers_par_defaut_crees(client):
    c, _, dossier = client
    page = c.get("/reglages").text
    assert "reglages.json" in page and "compte_principal.json" in page
    assert (dossier / "reglages" / "reglages.json").exists()
    assert (dossier / "reglages" / "compte_principal.json").exists()


def test_reglages_enregistrement_valide(client):
    c, _, dossier = client
    r = c.post("/reglages", data={"fichier": "reglages.json", "contenu": '{"lobby_url": "https://exemple.test/fr/"}'},
               follow_redirects=False)
    assert r.status_code == 303
    assert '"https://exemple.test/fr/"' in (dossier / "reglages" / "reglages.json").read_text(encoding="utf-8")
    assert stat.S_IMODE(os.stat(dossier / "reglages" / "reglages.json").st_mode) == 0o600
    assert "Réglages enregistrés." in c.get("/reglages?fichier=reglages.json&ok=1").text


def test_reglages_json_invalide_refuse_sans_ecraser(client):
    c, _, dossier = client
    c.get("/reglages")
    avant = (dossier / "reglages" / "reglages.json").read_text(encoding="utf-8")
    r = c.post("/reglages", data={"fichier": "reglages.json", "contenu": "{pas du json"})
    assert r.status_code == 400
    assert "JSON invalide" in r.text and "{pas du json" in r.text  # le texte saisi est conservé
    assert (dossier / "reglages" / "reglages.json").read_text(encoding="utf-8") == avant


def test_reglages_doit_etre_un_objet_et_url_valide(client):
    c, _, _ = client
    assert c.post("/reglages", data={"fichier": "reglages.json", "contenu": "[1]"}).status_code == 400
    r = c.post("/reglages", data={"fichier": "reglages.json", "contenu": '{"lobby_url": "javascript:1"}'})
    assert r.status_code == 400 and "lobby_url" in r.text


def test_reglages_nom_de_fichier_dangereux_refuse(client):
    c, _, dossier = client
    for nom in ("../identifiants.json", "inconnu.json", "a/b.json"):
        r = c.post("/reglages", data={"fichier": nom, "contenu": "{}"})
        assert r.status_code == 400
    assert not (dossier / "identifiants.json").exists()


def test_reglages_defaut_et_url_lobby_a_chaud(client):
    c, _, _ = client
    from bogam import config, reglages
    assert reglages.url_lobby() == config.LOBBY_URL  # pas de fichier : valeur par défaut
    c.post("/reglages", data={"fichier": "reglages.json", "contenu": '{"lobby_url": "https://exemple.test/fr/"}'})
    assert reglages.url_lobby() == "https://exemple.test/fr/"  # pris en compte sans redémarrage
    c.post("/reglages/defaut", data={"fichier": "reglages.json"})
    assert reglages.url_lobby() == config.LOBBY_URL


def test_reglages_n_affiche_pas_les_identifiants(client):
    c, _, _ = client
    c.post("/identifiants", data={"email": "a@b.fr", "mot_de_passe": "secret"})
    page = c.get("/reglages").text
    assert "secret" not in page and "identifiants.json" not in page
