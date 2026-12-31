// What was said before the visit, weeks of it, relative to today: made up, like who says it.
import i18n from "@/i18n";
import type { Attached } from "@/features/messages/pictures";

import type { Who } from "./as";
import poster from "./poster.webp?url";

export type Room = "general" | "tuesday" | "snacks" | "crew" | "home" | "chores" | "mei" | "theo" | "ines";
export type Line = {
  at: number;
  room: Room;
  by: Who;
  text: string;
  /** Names the line, for another to answer it (re). */
  id?: string;
  re?: string;
  /** Who reacts, by emoji. */
  react?: Partial<Record<"👍" | "❤️" | "😂" | "😮" | "😢" | "🎉", Who[]>>;
  with?: () => Promise<Attached>;
  /** Not read by you yet. */
  unread?: boolean;
};

export async function story(now: number): Promise<Line[]> {
  const t = i18n.t;
  const fr = i18n.language === "fr";
  const say = (en: string, french: string) => (fr ? french : en);
  const lines: Line[] = [];
  /** Adds what is said in a room, a minute or two apart from at on; nothing that would be later than the last hour. */
  const talk = (room: Room, at: number, ...said: Omit<Line, "at" | "room">[]) => {
    if (at < now - 90 * 60_000) lines.push(...said.map((s, i) => ({ ...s, room, at: at + i * 100_000 })));
  };
  /** A time of a day before today. */
  const ago = (days: number, time: string) => {
    const d = new Date(now);
    d.setDate(d.getDate() - days);
    const [h, m] = time.split(":").map(Number);
    return d.setHours(h, m, 0, 0);
  };
  /** The nth Tuesday back, before today; plus so many days. */
  const last = ((new Date(now).getDay() + 4) % 7) + 1;
  const tuesday = (n: number, time: string, plus = 0) => ago(last + 7 * (n - 1) - plus, time);

  const [tue, food] = [t("landing.club.tuesday"), t("landing.club.snacks")];

  talk("general", tuesday(3, "18:10", -3),
    { by: "ines", text: say(`Welcome to our new place! Film nights go in #${tue}, food in #${food}, and everything else here.`, `Bienvenue chez nous ! Les séances vont dans #${tue}, le ravitaillement dans #${food}, et tout le reste ici.`), react: { "🎉": ["theo", "mei", "nadia", ""] } },
    { by: "theo", text: say("Writing to you from the projection booth. It's dusty. I love it.", "Je vous écris depuis la cabine de projection. C'est plein de poussière. J'adore.") },
    { by: "nadia", text: say("So I can finally hear about film night without hearing about Théo's lens collection?", "Donc je peux enfin suivre les séances sans suivre la collection d'objectifs de Théo ?"), id: "lens", react: { "😂": ["ines", "mei", "", "jo"] } },
    { by: "theo", re: "lens", text: say("The lenses will get their own channel. One day.", "Les objectifs auront leur propre salon. Un jour.") });
  talk("general", tuesday(3, "12:30", -2),
    { by: "jo", text: say("Hi, Jo here, the one who fell asleep during the western. I stand by it: it was a very restful western.", "Salut, ici Jo, qui a dormi pendant le western. J'assume : c'était un western très reposant."), react: { "😂": ["mei", "nadia", ""] } },
    { by: "mei", text: say("You snored in time with the music, it was almost better that way", "Tu ronflais en rythme avec la musique, c'était presque mieux comme ça") });
  talk("snacks", tuesday(3, "20:15", -1),
    { by: "nadia", text: say("Snack duty, in order: me, then Jo, then Karim. No excuses, the popcorn machine has **one** button.", "Le tour des grignotages : moi, puis Jo, puis Karim. Pas d'excuse, la machine à pop-corn a **un** bouton.") },
    { by: "theo", text: say("Sweet or salty?", "Sucré ou salé ?"), id: "salt" },
    { by: "mei", re: "salt", text: say("Both. Same bowl. I will not be taking questions.", "Les deux. Dans le même bol. Je ne répondrai à aucune question."), react: { "😮": ["jo"], "😂": ["nadia", ""] } });
  talk("tuesday", tuesday(3, "12:05"),
    { by: "ines", text: say("Tonight: **The Last Train to Ostend**, 1 h 52. Doors at `7:45`, as always.", "Ce soir : **Le Dernier Train pour Ostende**, 1 h 52. Portes à `19h45`, comme toujours."), react: { "👍": ["", "mei", "jo"] } },
    { by: "theo", text: say("The projector is warm. The bulb has 80 hours left in it, I counted.", "Le projecteur est chaud. Il reste 80 heures à la lampe, j'ai compté.") });
  talk("tuesday", tuesday(3, "22:40"),
    { by: "nadia", text: say("That scene on the platform…", "Cette scène sur le quai…"), react: { "😢": ["mei", "jo", "ines"] } },
    { by: "jo", text: say("Wait, the conductor was the brother **the whole time**?", "Attendez, le contrôleur était le frère **depuis le début** ?"), id: "brother" },
    { by: "", re: "brother", text: say("From the very first shot! Look at his gloves.", "Dès le premier plan ! Regarde ses gants."), react: { "😮": ["jo", "nadia"] } },
    { by: "jo", text: say("I need to see it again", "Il faut que je le revoie") });
  talk("general", tuesday(3, "09:05", 1),
    { by: "ines", text: say("**House rules**, the short version:\n- phones off once the lights go down\n- whoever loses the vote picks the short film\n- no talking over the last ten minutes, *Théo*", "**Le règlement**, version courte :\n- téléphones éteints dès que la lumière baisse\n- qui perd le vote choisit le court métrage\n- on ne parle pas pendant les dix dernières minutes, *Théo*"), id: "rules", react: { "👍": ["", "jo", "nadia", "mei"] } },
    { by: "theo", re: "rules", text: say("It was ONE time", "C'était UNE fois") });
  talk("general", tuesday(2, "19:20", -2),
    { by: "nadia", text: say("I found a red velvet curtain, 3 m by 2.5, twenty euros. Do we want it?", "J'ai trouvé un rideau de velours rouge, 3 m sur 2,50, vingt euros. On le veut ?"), id: "curtain" },
    { by: "", re: "curtain", text: say("We don't want it, we *need* it", "On ne le veut pas, il nous le *faut*"), react: { "❤️": ["nadia", "mei"] } },
    { by: "ines", text: say("Take it, the club pays!", "Prends-le, c'est le club qui paie !") });
  talk("snacks", tuesday(2, "18:30", -1),
    { by: "jo", text: say("My turn tomorrow. Is 2 kg of corn a lot?", "C'est mon tour demain. 2 kg de maïs, c'est beaucoup ?"), id: "corn" },
    { by: "nadia", re: "corn", text: say("Jo. That's about eighty litres of popcorn.", "Jo. Ça fait à peu près quatre-vingts litres de pop-corn.") },
    { by: "jo", text: say("So… enough?", "Donc… assez ?"), react: { "😂": ["nadia", "ines", "mei", "theo", ""] } });
  talk("home", tuesday(2, "19:00", -1),
    { by: "", text: say("The boiler man comes on Thursday between 8 and 12, so probably at 12:30", "Le chauffagiste passe jeudi entre 8 h et 12 h, donc sans doute à 12 h 30") },
    { by: "jo", text: say("I'll be in", "Je serai là"), react: { "❤️": ["", "nadia"] } },
    { by: "nadia", text: say("And who finished the good jam?", "Et qui a fini la bonne confiture ?"), id: "jam" },
    { by: "jo", re: "jam", text: say("Define *good*", "Définis *bonne*"), react: { "😂": [""] } });
  talk("tuesday", tuesday(2, "18:50"),
    { by: "", text: say("Ten minutes late, start with the short!", "Dix minutes de retard, commencez par le court !") },
    { by: "ines", text: say("We're starting with the trailer Théo made up", "On commence par la bande-annonce inventée par Théo") },
    { by: "theo", text: say("*In a world… where one man… forgot to rewind…*", "*Dans un monde… où un homme… a oublié de rembobiner…*"), react: { "😂": ["mei", "nadia", "jo", ""] } });
  talk("tuesday", tuesday(2, "22:55"),
    { by: "mei", text: say("Best short we've shown so far. I want to live in that lighthouse.", "Le meilleur court qu'on ait passé. Je veux vivre dans ce phare."), react: { "❤️": ["ines", "nadia"] } });
  talk("ines", tuesday(2, "20:30", 1),
    { by: "ines", text: say("Would you be an admin? You'd only have to be reasonable twice a week", "Tu veux bien être admin ? Il suffit d'être raisonnable deux fois par semaine") },
    { by: "", text: say("I can do once", "Je peux faire une fois") },
    { by: "ines", text: say("Deal", "Vendu"), react: { "👍": [""] } });
  talk("crew", tuesday(2, "21:10", 2),
    { by: "theo", text: say("The bulb is down to 60 hours. A new one is 89 euros, there's enough in the tin.", "La lampe n'a plus que 60 heures. Une neuve coûte 89 euros, il y a assez dans la caisse."), id: "bulb" },
    { by: "ines", re: "bulb", text: say("Order it. Karim, can you pick it up?", "Commande-la. Karim, tu peux aller la chercher ?") },
    { by: "", text: say("Thursday, on my way home", "Jeudi, en rentrant"), react: { "👍": ["ines", "theo"] } });
  talk("general", tuesday(2, "20:40", 3),
    { by: "mei", text: say("The curtain is up! It hides the boiler **and** it looks like a real cinema", "Le rideau est posé ! Il cache la chaudière **et** ça ressemble à un vrai cinéma"), react: { "🎉": ["ines", "nadia", "", "theo", "jo"] } });
  talk("general", tuesday(1, "17:35", -1),
    { by: "jo", text: say("Could anyone lend me a bike tomorrow? The last bus leaves at 10:50 and the film ends at 11", "Quelqu'un peut me prêter un vélo demain ? Le dernier bus part à 22h50 et le film finit à 23h"), id: "bike" },
    { by: "", re: "bike", text: say("Take mine, I'm walking. Careful with the front brake, it has opinions.", "Prends le mien, je rentre à pied. Attention au frein avant, il a des avis."), react: { "❤️": ["jo"] } });
  talk("tuesday", tuesday(1, "19:02"),
    { by: "nadia", text: say("The door code is 1234 again. Who?", "Le code de la porte est redevenu 1234. Qui ?") },
    { by: "theo", text: say("I call it *accessibility*", "J'appelle ça de *l'accessibilité*"), react: { "😂": ["jo", "mei"] } },
    { by: "ines", text: say("Changed. Ask me for it in private.", "Changé. Demandez-le-moi en privé.") });
  talk("tuesday", tuesday(1, "23:10"),
    { by: "jo", text: say("I stayed awake. The whole film. I'd like that written down somewhere.", "J'ai tenu. Tout le film, les yeux ouverts. J'aimerais que ce soit écrit quelque part."), id: "awake", react: { "🎉": ["ines", "mei", "nadia", "theo", ""] } },
    { by: "ines", re: "awake", text: say("Entered in the register", "Consigné au registre") });
  talk("mei", ago(1, "18:40"),
    { by: "mei", text: say("Did you keep your ticket from the very first night? I'm making a wall of them", "Tu as gardé ton ticket de la toute première séance ? J'en fais un mur") },
    { by: "", text: say("Yes! In a coat. Somewhere.", "Oui ! Dans un manteau. Quelque part.") },
    { by: "mei", text: say("Which coat", "Quel manteau") },
    { by: "", text: say("That is the question", "C'est toute la question"), react: { "😂": ["mei"] } });
  talk("general", ago(1, "18:05"),
    { by: "jo", text: say("The programme so far, with the running times for those who take the bus", "Le programme jusqu'ici, avec les durées pour ceux qui prennent le bus"), with: async () => ({ kind: "file", blob: new File([programme(say)], say("programme.txt", "programme.txt"), { type: "text/plain" }) }), react: { "👍": ["ines", ""] } },
    { by: "", text: say("Perfect, I'll print it for the door", "Parfait, je l'imprime pour la porte") });
  talk("snacks", ago(1, "19:10"),
    { by: "", text: say("My turn this week: olives, crackers, and something warm", "C'est mon tour cette semaine : olives, crackers, et quelque chose de chaud"), id: "warm", react: { "❤️": ["nadia", "jo"] } });
  talk("home", ago(1, "20:15"),
    { by: "nadia", text: say("Rent is paid, internet too. The receipts are on the fridge.", "Le loyer est payé, internet aussi. Les reçus sont sur le frigo."), react: { "👍": ["", "jo"] } });
  talk("chores", ago(1, "20:30"),
    { by: "nadia", text: say("This week:\n```\nkitchen   Karim\nbathroom  Jo\nbins      Nadia\n```", "Cette semaine :\n```\ncuisine       Karim\nsalle de bain Jo\npoubelles     Nadia\n```"), react: { "👍": ["jo"], "😢": [""] } });
  talk("theo", ago(1, "21:05"),
    { by: "theo", text: say("If the cable fails on Tuesday, I have a plan B. It involves a bed sheet and a lot of optimism.", "Si le câble lâche mardi, j'ai un plan B. Il comprend un drap et beaucoup d'optimisme.") },
    { by: "", text: say("And plan A?", "Et le plan A ?") },
    { by: "theo", text: say("You, bringing the cable", "Toi, qui apportes le câble"), react: { "😂": [""] } });

  /** Within the last hour. */
  const lately = (minutes: number, room: Room, by: Who, text: string, more?: Partial<Line>) => lines.push({ at: now - minutes * 60_000, room, by, text, ...more });
  lately(58, "tuesday", "mei", say("Our new poster! I may have got carried away.", "Notre nouvelle affiche ! Je me suis peut-être laissé emporter."), {
    with: async () => ({ kind: "picture", blob: await (await fetch(poster)).blob() }), react: { "❤️": ["ines", "theo", "nadia", ""], "🎉": ["jo"] },
  });
  lately(55, "tuesday", "", say("Printing it as big as the shop allows", "Je l'imprime aussi grand que la boutique le permet"));
  lately(43, "tuesday", "ines", say("Last call to vote: **Playtime**, or **The Lighthouse Keeper's Cat**?", "Dernier appel pour le vote : **Playtime**, ou **Le Chat du gardien de phare** ?"), { id: "vote" });
  lately(41, "tuesday", "nadia", say("Playtime. I want to count the glass doors.", "Playtime. Je veux compter les portes vitrées."), { re: "vote" });
  lately(40, "tuesday", "jo", say("The cat. Obviously.", "Le chat. Évidemment."), { re: "vote", react: { "😂": ["mei"] } });
  lately(21, "tuesday", "ines", t("landing.club.vote"), { unread: true, react: { "🎉": ["theo", "nadia"], "😢": ["jo"] } });
  lately(19, "tuesday", "theo", t("landing.club.doors"), { id: "doors", unread: true });
  lately(17, "tuesday", "mei", t("landing.club.cable"), { re: "doors", unread: true });
  lately(12, "snacks", "nadia", say("@Karim is *something warm* the cheese thing? Please say it's the cheese thing", "@Karim *quelque chose de chaud*, c'est le truc au fromage ? Dis-moi que c'est le truc au fromage"), { re: "warm", unread: true });
  lately(8, "mei", "mei", say("Found it! You left the coat at the club, the ticket was in it. I win.", "Trouvé ! Tu avais laissé le manteau au club, le ticket était dedans. J'ai gagné."), { unread: true });
  return lines.sort((a, b) => a.at - b.at);
}

const programme = (say: (en: string, fr: string) => string) =>
  [
    [say("The Last Train to Ostend", "Le Dernier Train pour Ostende"), "1 h 52"],
    [say("The Lighthouse (short)", "Le Phare (court métrage)"), "0 h 14"],
    [say("Three Umbrellas", "Trois Parapluies"), "1 h 37"],
    [say("The Clockmaker's Holiday", "Les Vacances de l'horloger"), "2 h 01"],
  ]
    .map(([film, length]) => `${film.padEnd(32)}${length}`)
    .join("\n");
