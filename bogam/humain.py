"""Petits gestes pour que le navigateur agisse à un rythme humain."""
import asyncio
import random


async def pause(minimum: float = 0.6, maximum: float = 1.8) -> None:
    """Attend un temps aléatoire."""
    await asyncio.sleep(random.uniform(minimum, maximum))


async def taper(page, selecteur: str, texte: str) -> None:
    """Clique dans un champ puis tape le texte lettre par lettre, à vitesse variable."""
    await page.click(selecteur)
    await pause(0.2, 0.6)
    for lettre in texte:
        await page.keyboard.type(lettre)
        await asyncio.sleep(random.uniform(0.05, 0.18))
