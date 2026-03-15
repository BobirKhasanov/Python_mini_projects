# YouTube cookies (YOUTUBE_COOKIES)

Cookies let the bot download from YouTube when it would otherwise show "Sign in to confirm you're not a bot". The app uses them only for **yt-dlp** (music/search downloads), not for other extractors.

## Format

**Netscape HTTP Cookie File** (the same format curl and yt-dlp use). Example:

```
# Netscape HTTP Cookie File
# https://curl.haxx.se/rfc/cookie_spec.html

.youtube.com	TRUE	/	FALSE	1806002521	SID	...
.youtube.com	TRUE	/	TRUE	1806002521	__Secure-1PSID	...
```

Export from a browser where you’re logged into YouTube (see below).

---

## How to set

### Option A: File path (local / server with disk)

Set `YOUTUBE_COOKIES` to the **absolute path** to the cookie file:

```bash
export YOUTUBE_COOKIES=/path/to/youtube_cookies.txt
```

The file must exist when the app starts.

### Option B: Raw content (env with newlines)

Put the **whole Netscape file content** in `YOUTUBE_COOKIES`. The app writes it to a temp file and uses that for yt-dlp.

- In `.env` you can use `\n` for newlines in the value.
- Some hosts allow multi-line env vars; then you can paste the file as-is.

### Option C: Base64 (recommended for GitHub / Railway)

1. Save the Netscape cookie file (e.g. `cookies.txt`).
2. Base64-encode it:
   ```bash
   base64 -i cookies.txt | tr -d '\n' > cookies_b64.txt
   ```
3. Set `YOUTUBE_COOKIES` to that **single line** (contents of `cookies_b64.txt`).

The app decodes it at startup and writes the decoded content to a temp file.

---

## GitHub

- **Secrets (Actions / deploy):**  
  Put the cookie value in a **repository secret** (e.g. `YOUTUBE_COOKIES`).  
  Use **Option C (base64)** so the secret is one line and has no newlines.
- **Where:** Repo → Settings → Secrets and variables → Actions (or your deploy flow) → New repository secret → name `YOUTUBE_COOKIES`, value = base64 string or raw content.

Your workflow or deploy step should expose that secret as the `YOUTUBE_COOKIES` env var when starting the bot.

---

## Railway

- **Variables:** Project → your service → **Variables** → add variable `YOUTUBE_COOKIES`.
- **Value:** Use **Option C (base64)**:
  1. Export cookies to a Netscape file.
  2. Base64-encode (e.g. `base64 -i cookies.txt | tr -d '\n'`).
  3. Paste the **single line** as the value of `YOUTUBE_COOKIES`.
- Redeploy after changing the variable so the new value is picked up.

---

## When to renew

Renew when:

- YouTube starts returning **"Sign in to confirm you're not a bot"** again for the bot, or
- You get **login or permission errors** from yt-dlp, or
- It’s been a **long time** (e.g. 1–2 months); session cookies often expire or rotate.

There is no fixed schedule; it depends on Google’s cookie lifetime and how you use the account.

---

## How to renew

1. **Export again** from a browser where you’re logged into YouTube (same steps you used the first time).
2. **Replace** the value of `YOUTUBE_COOKIES`:
   - **File path:** overwrite the file and keep the path the same; restart the app if it only reads at startup.
   - **Env / base64:** update the secret or variable with the new file content (or new base64), then **restart or redeploy** the app so it reloads env.
3. **GitHub:** Update the repo secret, then re-run the workflow or redeploy.
4. **Railway:** Edit the `YOUTUBE_COOKIES` variable (paste new base64 or content), then redeploy the service.

No code changes are needed; only the cookie value and a restart/redeploy.

---

## Exporting cookies from the browser

1. Install an extension that can export cookies in **Netscape** format, e.g.:
   - Chrome: “Get cookies.txt LOCALLY” / “cookies.txt”
   - Firefox: “cookies.txt”
2. Open **youtube.com** and make sure you’re logged in.
3. Use the extension to **export** for `youtube.com` (and optionally `.youtube.com`) and save as a `.txt` file.
4. Use that file as the cookie source for **Option A**, or its content/base64 for **Option B/C**.

Keep the file and your env/secret private; don’t commit them to the repo.
