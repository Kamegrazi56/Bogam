"""Connexion au lobby Ogame (https://lobby.ogame.gameforge.com/fr_FR/).

Ce qui a été observé sur le vrai site (28/11/2026) :
- la page affiche d'abord « S'inscrire » ; il faut cliquer sur l'onglet « Se connecter » ;
- le formulaire s'appelle `form#loginForm` avec `input[name=email]` et `input[name=password]` ;
- l'envoi appelle `.../authProviders/mauth/sessions` ;
- avec un compte bidon, le site a répondu 409 « CHALLENGE_REQUIRED » (captcha).

Non observé (pas de vrai compte à disposition) : la réponse exacte en cas de succès.
On considère donc la connexion réussie si la réponse est 2xx ET que le formulaire
de connexion a disparu de la page.
"""
from dataclasses import dataclass
from playwright.async_api import TimeoutError as DelaiDepasse
from playwright.async_api import async_playwright

from . import config, humain, reglages


@dataclass
class Resultat:
    etat: str  # "connecte" | "captcha" | "refuse" | "erreur"
    message: str


async def se_connecter(email: str, mot_de_passe: str) -> Resultat:
    async with async_playwright() as p:
        navigateur = await p.chromium.launch(headless=True)
        try:
            contexte = await navigateur.new_context(locale="fr-FR")
            page = await contexte.new_page()
            await page.goto(reglages.url_lobby(), wait_until="networkidle", timeout=60000)
            await humain.pause()

            bouton_cookies = page.get_by_role("button", name="Accepter les cookies")
            if await bouton_cookies.count():
                await bouton_cookies.click()
                await humain.pause()

            await page.get_by_text("Se connecter", exact=True).first.click()
            await humain.pause()

            await humain.taper(page, "#loginForm input[name=email]", email)
            await humain.pause(0.4, 1.2)
            await humain.taper(page, "#loginForm input[name=password]", mot_de_passe)
            await humain.pause(0.4, 1.2)

            try:
                async with page.expect_response(
                    lambda r: "/authProviders/" in r.url and r.request.method == "POST",
                    timeout=20000,
                ) as reponse_attendue:
                    await page.locator("#loginForm button[type=submit]").click()
                reponse = await reponse_attendue.value
            except DelaiDepasse:
                return Resultat("erreur", "Le site n'a pas répondu à la demande de connexion.")

            if reponse.status == 409 and "CHALLENGE_REQUIRED" in await reponse.text():
                return Resultat(
                    "captcha",
                    "Le site demande de prouver que vous n'êtes pas un robot (captcha). "
                    "Bogam ne le résout pas.",
                )
            if not reponse.ok:
                return Resultat("refuse", f"Le site a refusé la connexion (code {reponse.status}).")

            await page.wait_for_timeout(3000)
            if await page.locator("#loginForm").count():
                return Resultat("erreur", "Réponse positive du site, mais la page de connexion est toujours là.")

            await contexte.storage_state(path=str(config.fichier_session()))
            config.fichier_session().chmod(0o600)
            return Resultat("connecte", "Connecté au lobby Ogame.")
        except Exception as erreur:  # le message est affiché à l'utilisateur
            return Resultat("erreur", f"Erreur pendant la connexion : {type(erreur).__name__}.")
        finally:
            await navigateur.close()
