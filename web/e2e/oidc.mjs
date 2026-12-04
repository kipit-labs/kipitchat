// A fake OpenID Connect provider for the UI tests, standing in for kipitid: the code flow with PKCE, RS256 ID tokens,
// a sign-in form (email, name, admin of kipitchat, signed in an hour ago), a session cookie of its own, prompt=login,
// and sign-out. kipitid's own suite runs the client module against the real kipitid; this one tests kipitchat's side
// in a browser.
// Usage: node e2e/oidc.mjs <port> <app URL>
import { createHash, createSign, generateKeyPairSync, randomBytes } from "node:crypto";
import { createServer } from "node:http";

const port = Number(process.argv[2]);
const app = process.argv[3];
const issuer = `http://localhost:${port}`;
const client = { id: "kipitchat", secret: "e2e-oidc-secret-0123456789abcdef" };
const callback = `${app}/api/auth/oidc/callback`;

const { privateKey, publicKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
const jwk = { ...publicKey.export({ format: "jwk" }), kid: "e2e", alg: "RS256", use: "sig" };
const b64 = (v) => Buffer.from(typeof v === "string" ? v : JSON.stringify(v)).toString("base64url");
const random = () => randomBytes(24).toString("base64url");

const sessions = new Map(); // session cookie → person signed in here
const codes = new Map(); // code → { person, challenge, nonce }

function sign(claims) {
  const data = `${b64({ alg: "RS256", typ: "JWT", kid: "e2e" })}.${b64(claims)}`;
  return `${data}.${createSign("RSA-SHA256").update(data).sign(privateKey).toString("base64url")}`;
}

function cookie(req) {
  return /(?:^|;\s*)e2e_idp=([^;]+)/.exec(req.headers.cookie ?? "")?.[1];
}

function send(res, status, type, body, headers = {}) {
  res.writeHead(status, { "Content-Type": type, ...headers });
  res.end(body);
}

const escape = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

/** Sends the browser back to the app with a code for person. */
function grant(res, q, person, headers = {}) {
  const code = random();
  codes.set(code, { person, challenge: q.get("code_challenge"), nonce: q.get("nonce") });
  const back = new URL(callback);
  back.search = new URLSearchParams({ code, state: q.get("state"), iss: issuer }).toString();
  send(res, 302, "text/plain", "", { Location: back.toString(), ...headers });
}

async function raw(req) {
  let raw = "";
  for await (const chunk of req) raw += chunk;
  return raw;
}

const body = async (req) => new URLSearchParams(await raw(req));

async function handle(req, res) {
  const url = new URL(req.url, issuer);
  if (url.pathname === "/.well-known/openid-configuration") {
    return send(res, 200, "application/json", JSON.stringify({
      issuer,
      authorization_endpoint: `${issuer}/authorize`,
      token_endpoint: `${issuer}/token`,
      jwks_uri: `${issuer}/keys`,
      end_session_endpoint: `${issuer}/end_session`,
      response_types_supported: ["code"],
      subject_types_supported: ["public"],
      id_token_signing_alg_values_supported: ["RS256"],
      code_challenge_methods_supported: ["S256"],
      authorization_response_iss_parameter_supported: true,
    }));
  }
  if (url.pathname === "/keys") return send(res, 200, "application/json", JSON.stringify({ keys: [jwk] }));
  if (url.pathname === "/authorize") {
    const q = req.method === "POST" ? await body(req) : url.searchParams;
    if (q.get("client_id") !== client.id || q.get("redirect_uri") !== callback || q.get("response_type") !== "code" ||
        q.get("code_challenge_method") !== "S256" || !q.get("code_challenge") || !q.get("state")) {
      return send(res, 400, "text/plain", "bad authorization request");
    }
    if (req.method === "POST") {
      const email = q.get("email").trim().toLowerCase();
      const authTime = Math.floor(Date.now() / 1000) - (q.get("earlier") ? 3600 : 0);
      const admin = !!q.get("admin");
      // As kipitid, whose admins sign in with a second factor: the app's admin pages ask for it (amr "mfa").
      const person = { sub: `sub-${email}`, email, name: q.get("name"), groups: admin ? ["kipitchat:admin"] : [], amr: admin ? ["pwd", "mfa"] : ["pwd"], auth_time: authTime };
      const sid = random();
      sessions.set(sid, person);
      return grant(res, q, person, { "Set-Cookie": `e2e_idp=${sid}; Path=/; HttpOnly; SameSite=Lax` });
    }
    const person = sessions.get(cookie(req));
    if (person && q.get("prompt") !== "login") return grant(res, q, person);
    const hidden = [...q].map(([k, v]) => `<input type="hidden" name="${escape(k)}" value="${escape(v)}">`).join("");
    return send(res, 200, "text/html; charset=utf-8", `<!doctype html><html lang="en"><title>Fake kipitid</title>
<h1>Sign in to fake kipitid</h1><form method="post" action="/authorize">${hidden}
<label>Email <input name="email" type="email" required></label>
<label>Name <input name="name"></label>
<label><input name="admin" type="checkbox"> Admin of kipitchat</label>
<label><input name="earlier" type="checkbox"> Signed in an hour ago</label>
<button>Sign in</button></form>`);
  }
  if (url.pathname === "/token" && req.method === "POST") {
    const form = await body(req);
    const auth = Buffer.from((req.headers.authorization ?? "").replace(/^Basic /, ""), "base64").toString();
    const [id, secret] = auth ? auth.split(":").map(decodeURIComponent) : [form.get("client_id"), form.get("client_secret")];
    if (id !== client.id || secret !== client.secret) return send(res, 401, "application/json", '{"error":"invalid_client"}');
    const g = codes.get(form.get("code"));
    codes.delete(form.get("code"));
    const challenge = createHash("sha256").update(form.get("code_verifier") ?? "").digest("base64url");
    if (!g || form.get("redirect_uri") !== callback || challenge !== g.challenge) {
      return send(res, 400, "application/json", '{"error":"invalid_grant"}');
    }
    const now = Math.floor(Date.now() / 1000);
    const idToken = sign({ iss: issuer, aud: client.id, iat: now, exp: now + 600, nonce: g.nonce, email_verified: false, ...g.person });
    return send(res, 200, "application/json", JSON.stringify({ access_token: random(), token_type: "Bearer", expires_in: 600, id_token: idToken }));
  }
  if (url.pathname === "/end_session") {
    // As kipitid: only an ID token of the app signs the browser out.
    const hint = url.searchParams.get("id_token_hint") ?? "";
    const claims = hint.split(".").length === 3 ? JSON.parse(Buffer.from(hint.split(".")[1], "base64url").toString()) : {};
    if (claims.iss === issuer && claims.aud === client.id) sessions.delete(cookie(req));
    return send(res, 302, "text/plain", "", { Location: url.searchParams.get("post_logout_redirect_uri") ?? app });
  }
  send(res, 404, "text/plain", "not found");
}

createServer((req, res) => {
  handle(req, res).catch((e) => send(res, 500, "text/plain", String(e)));
}).listen(port);
