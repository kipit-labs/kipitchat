// The members answer when you write, by script and saying so: through the app's own requests and sockets, so who types,
// what is unread and the reactions are real.
import i18n from "@/i18n";
import type { Frame } from "@/lib/socket";
import { messagesApi, nonce, type Message } from "@/features/messages/api";
import { handle } from "@/features/messages/mentions";

import { as, members, people, type Who } from "./as";
import type { Club } from "./seed";
import type { PortSocket } from "./socket";

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/** What each says to anything, in turn, and to a word they listen for. */
function parts(): Record<Exclude<Who, "">, { says: string[]; hears?: [RegExp, string] }> {
  const say = (en: string, french: string) => (i18n.language === "fr" ? french : en);
  return {
    ines: {
      says: [
        say("Entered in the register, under *things people tell a demo*.", "Consigné au registre, à la page *ce qu'on dit à une démo*."),
        say("I'd argue, but I'm a script and my part is three lines long. This was the second.", "J'aurais bien débattu, mais je suis un script et mon rôle tient en trois répliques. C'était la deuxième."),
        say("Motion carried! Nobody voted, we're all scripted here.", "Motion adoptée ! Personne n'a voté, ici on est tous scriptés."),
      ],
      hears: [/\b(vote|playtime)\b/i, say("The vote is closed! I'm scripted to be very firm about that.", "Le vote est clos ! Mon script est très ferme là-dessus.")],
    },
    theo: {
      says: [
        say("Bold words to a script. I respect that.", "C'est courageux de dire ça à un script. Respect."),
        say("I read that three times. I'm a script, it took me no time at all.", "J'ai relu ça trois fois. Je suis un script, ça ne m'a pris aucun temps."),
        say("*In a world… where one visitor… talks to scripted people…*", "*Dans un monde… où une personne… parle à des gens scriptés…*"),
      ],
      hears: [/\b(lens|lenses|bulb|objectifs?|lampe)\b/i, say("At last, someone who asks. Sadly my script ends right where the lenses begin.", "Enfin quelqu'un qui demande. Hélas, mon script s'arrête là où les objectifs commencent.")],
    },
    mei: {
      says: [
        say("I'm a hundred lines of code and even I felt that", "Je ne suis que cent lignes de code et même moi, ça m'a fait quelque chose"),
        say("Framing this. Until you reload the page, then it's gone.", "J'encadre ce message. Jusqu'à ce que tu recharges la page, après il disparaît."),
        say("My script says to answer something clever here", "Mon script dit de répondre quelque chose de malin ici"),
      ],
      hears: [/\b(cable|câble|hdmi)\b/i, say("The cable!! A person would be relieved. I'm a script, so: `relief += 1`", "Le câble !! Une personne serait soulagée. Je suis un script, donc : `soulagement += 1`")],
    },
    nadia: {
      says: [
        say("Is there popcorn in this story? My script only cares about popcorn.", "Il y a du pop-corn dans cette histoire ? Mon script ne s'intéresse qu'au pop-corn."),
        say("Counter-offer: popcorn.", "Contre-proposition : du pop-corn."),
        say("I'd say more, but whoever wrote my script went out for popcorn", "J'en dirais plus, mais la personne qui écrit mon script est partie chercher du pop-corn"),
      ],
      hears: [/\b(cheese|fromage)\b/i, say("THE CHEESE THING! Best line in my whole script, thank you.", "LE TRUC AU FROMAGE ! La meilleure réplique de tout mon script, merci.")],
    },
    jo: {
      says: [
        say("Zzz… sorry, what? My script has me asleep until the credits.", "Zzz… pardon, quoi ? Mon script me fait dormir jusqu'au générique."),
        say("I agree with all of that. I'm a script, I agree with everything.", "D'accord avec tout. Je suis un script, je suis d'accord avec tout."),
        say("Can I borrow your bike? It's the only question in my script.", "Je peux t'emprunter ton vélo ? C'est la seule question de mon script."),
      ],
      hears: [/\b(bike|bicycle|vélo)\b/i, say("You remembered the bike! I'm scripted, but touched.", "Tu as pensé au vélo ! Je suis un script, mais un script ému.")],
    },
  };
}

/** Has the members come online, some in the voice channel, and answer the visitor. */
export function live(club: Club, open: new (url: string, as: Who) => PortSocket) {
  const script = parts();
  const cast = members.filter((who) => who !== "");
  const said = new Map<string, number>();
  const sockets = {} as Record<(typeof cast)[number], PortSocket>;
  const { rooms, ids } = club;

  /** Types a while in the channel, then sends the text there; nothing once they may not. */
  const write = async (who: (typeof cast)[number], channel: string, body: string, reply_to?: string) => {
    sockets[who].send(JSON.stringify({ t: "typing", d: { channel_id: channel } }));
    await wait(1200 + Math.min(body.length * 25, 2500));
    return as(who, () => messagesApi.send(channel, { nonce: nonce(), body, reply_to }));
  };

  /** Who answers m in a community: who it mentions or replies to, else each in turn. */
  let turn = 0;
  const answerer = (m: Message) => {
    const body = m.body.toLowerCase();
    const inRoom = cast.filter((who) => (m.channel_id === rooms.crew ? who === "ines" || who === "theo" : m.community_id === club.id || who === "nadia" || who === "jo"));
    return (
      inRoom.find((who) => body.includes(`@${handle(people[who]).toLowerCase()}`)) ??
      inRoom.find((who) => m.reply_to?.author_id === ids[who]) ??
      inRoom.find((who) => script[who].hears?.[0].test(m.body)) ??
      inRoom[turn++ % inRoom.length]
    );
  };

  const answer = async (who: (typeof cast)[number], m: Message) => {
    const { says, hears } = script[who];
    const n = said.get(who) ?? 0;
    const heard = hears?.[0].test(m.body);
    if (!heard) said.set(who, n + 1);
    await wait(900);
    const emoji = m.picture ? "❤️" : (["😂", "👍", "🎉", "😮"] as const)[m.body.length % 4];
    await as(who, () => messagesApi.react(m.channel_id, m.id, emoji, true));
    await write(who, m.channel_id, heard ? hears![1] : says[n % says.length], m.community_id ? m.id : undefined);
  };

  // One hears what is said in the communities for them all: a turn is one's.
  const answered = new Set<string>();
  for (const who of cast) {
    const socket = new open(`${location.origin}/api/ws`, who);
    sockets[who] = socket;
    socket.onmessage = (e) => {
      const f = JSON.parse(e.data) as Frame;
      if (f.t !== "message.new") return;
      const m = f.d as Message;
      if (m.author_id !== ids[""] || m.missed_call || answered.has(m.id)) return;
      answered.add(m.id);
      // Refused when you deleted it, or them, meanwhile.
      answer(m.community_id ? answerer(m) : who, m).catch(() => {});
    };
  }
  for (const who of ["ines", "theo"] as const)
    sockets[who].onopen = () => sockets[who].send(JSON.stringify({ t: "voice.join", d: { channel_id: rooms.foyer } }));

  const say = (en: string, french: string) => (i18n.language === "fr" ? french : en);
  void (async () => {
    await wait(5000);
    if (answered.size) return; // you wrote first
    const { id } = await write("theo", rooms.tuesday, say("Karim is reading us, I can feel it. Well, a script can't feel. But say something, we answer!", "Karim nous lit, je le sens. Enfin, un script ne sent rien. Mais dis quelque chose, on répond !"));
    await wait(1500);
    await as("mei", () => messagesApi.react(rooms.tuesday, id, "😂", true));
  })().catch(() => {});
}
