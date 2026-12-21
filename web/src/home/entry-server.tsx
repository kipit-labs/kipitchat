import { renderToStaticMarkup } from "react-dom/server";

import { HomePage } from "./HomePage";
import { languages, type Language } from "./i18n";

export { languages };

export const render = (lang: Language, open: boolean) => renderToStaticMarkup(<HomePage lang={lang} open={open} />);
