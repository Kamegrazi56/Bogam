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
