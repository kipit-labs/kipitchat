// The tab's title: the page's name, after the unread badge, so each page names itself without knowing of unreads.
let page = "kipitchat";
let badge = "";

const show = () => (document.title = badge + page);

/** Names the tab after the page; name is "" for the home. */
export function setTitle(name: string) {
  page = name ? `${name} · kipitchat` : "kipitchat";
  show();
}

/** The unread badge before the page's name: "(3) " for three mentions, "• " for unread messages only, else "". */
export function setTitleBadge(mentions: number, unread: boolean) {
  badge = mentions ? `(${mentions}) ` : unread ? "• " : "";
  show();
}
