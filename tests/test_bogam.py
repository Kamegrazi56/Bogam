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
