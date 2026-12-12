---
id: custom-domain
title: Custom domain with Cloudflare
type: runbook
summary: Route a custom subdomain to Cloud Run through Cloudflare with origin header rewriting, a scanner-blocking WAF rule, and OAuth callback configuration.
tags: [custom-domain, cloudflare, cloud-run, dns, oauth, waf, security, runbook]
---

# Custom domain with Cloudflare

## Purpose

Expose the Cloud Run service on a branded custom subdomain (such as `parlay.example.com`) through Cloudflare.

The app requires root-level mounting (`/`). All template links, static asset paths (`/static/...`), HTMX endpoints,
redirects, and session cookies assume the app lives at `/`. Using a dedicated subdomain satisfies this requirement
without rewriting application code.

## Preconditions

- The app is deployed to Cloud Run and has a working `.run.app` service URL (for example,
  `parlay-club-424437296088.us-central1.run.app`).
- The parent domain is active in Cloudflare with SSL/TLS encryption set to **Full (strict)**.
- Admin access to the GitHub repository to set Actions variables.
- Permission to edit OAuth 2.0 Client credentials in Google Cloud Console.

## Steps

### 1. Create the Cloudflare DNS record

1. Log in to the Cloudflare dashboard and select the parent domain.
2. Go to **DNS → Records → Add record**.
3. Configure the CNAME:
   - **Type:** `CNAME`
   - **Name:** `parlay` (or your chosen subdomain prefix)
   - **Target:** The assigned Cloud Run hostname (e.g. `SERVICE-PROJECT_NUMBER.REGION.run.app`, without `https://`)
   - **Proxy status:** **Proxied** (orange cloud enabled)
   - **TTL:** Auto
4. Save the record.

### 2. Configure the Cloudflare Origin Rule

Cloud Run validates the HTTP `Host` header on incoming requests. If the header contains the custom domain instead of the
`.run.app` hostname, Cloud Run returns HTTP 404. An Origin Rule rewrites the header before traffic hits Cloud Run.

1. In Cloudflare, navigate to **Rules → Origin Rules**.
2. Click **Create rule**.
3. Name the rule: `Cloud Run Host Rewrite`.
4. Under **When incoming requests match...**, select **Custom filter expression**:
   - **Field:** `Hostname`
   - **Operator:** `equals`
   - **Value:** `parlay.example.com`
5. Under **Host Header**, select **Rewrite to...**:
   - Choose **Override to single value**.
   - Enter your Cloud Run hostname (e.g. `SERVICE-PROJECT_NUMBER.REGION.run.app`).
6. Click **Deploy**.

### 3. Block scanner paths with a WAF custom rule

Bots probe paths the app does not serve (`/wp-login.php`, `/.env`, `/.git/config`), and each probe wakes a
scaled-to-zero Cloud Run instance for a cold start. A free-plan WAF Custom Rule blocks them at Cloudflare's edge, so
they never reach Cloud Run or bill an instance.

1. In Cloudflare, navigate to **Security → WAF → Custom rules**.

2. Click **Create rule**.

3. Name the rule: `Block scanner paths`.

4. Under **When incoming requests match...**, select **Edit expression** and enter:

   ```text
   (http.request.uri.path contains "/wp-includes")
   or (http.request.uri.path contains "/wp-login.php")
   or (http.request.uri.path contains "/wp-json")
   or (http.request.uri.path contains "/xmlrpc.php")
   or (http.request.uri.path contains "/.env")
   or (http.request.uri.path contains "/.git")
   or (http.request.uri.path contains "/service-account.json")
   or (http.request.uri.path contains ".php")
   ```

5. Under **Then take action...**, choose **Block**.

6. Click **Deploy**.

The expression matches only paths the app never serves, so a real route cannot hit it: the app serves no `.php` file and
no `/.git`, `/.env`, or WordPress path. One custom rule is enough, and the Free plan includes it. After deploy, check
**Security → Events** for blocked probes and confirm no member request was blocked.

### 4. Update the BASE_URL repository variable

The app reads `BASE_URL` to construct OAuth callback redirects, session cookie scopes, and absolute links.

From the repository clone, set the updated URL:

```sh
gh variable set BASE_URL --body "https://parlay.example.com"
```

Trigger a deploy so Cloud Run restarts with the new `BASE_URL`:

```sh
gh workflow run deploy.yml
```

`BASE_URL` also builds group invite links. With it set, every `/groups` card shows
`https://parlay.example.com/join/{token}`. Without it, the link follows the request's `Host`, which the Cloudflare
origin rule from step 2 has rewritten to the `.run.app` hostname.

### 5. Register the Google OAuth callback

Google rejects sign-in attempts if the redirect URI is not pre-registered.

1. Open the [Google Cloud Console Credentials](https://console.cloud.google.com/apis/credentials) page for the project.

2. Under **OAuth 2.0 Client IDs**, select the Web client used by the app.

3. Under **Authorized redirect URIs**, add the custom domain callback:

   ```text
   https://parlay.example.com/auth/google/callback
   ```

4. Keep the direct `.run.app` callback in the list as a fallback:

   ```text
   https://SERVICE-PROJECT_NUMBER.REGION.run.app/auth/google/callback
   ```

5. Click **Save**.

## Rollback

If traffic fails or the custom domain has issues:

1. Revert `BASE_URL` in GitHub variables:

   ```sh
   gh variable set BASE_URL --body "https://SERVICE-PROJECT_NUMBER.REGION.run.app"
   ```

2. Redeploy the service.

3. Disable the `Block scanner paths` WAF rule if it blocks a legitimate request, and check **Security → Events** for the
   matched path before narrowing the expression.

4. Share the direct `.run.app` URL with users while debugging Cloudflare rules.

## Verify

1. In a terminal, verify DNS resolution and HTTPS handshake:

   ```sh
   curl -sI https://parlay.example.com/healthz
   ```

   Expect an `HTTP/2 200` response.

2. Open `https://parlay.example.com` in a browser.

3. Confirm static assets load correctly from `/static/app.css` and `/static/htmx.min.js`.

4. Click **Sign in with Google**.
   - Verify the Google consent screen appears.
   - Complete sign-in and confirm you land back on `/groups` or `/join` with an active session cookie (`pc_session`).

5. Open `/groups` and check that an invite link starts with `https://parlay.example.com/join/`. A `.run.app` link means
   `BASE_URL` did not reach the revision.

6. Confirm the WAF rule blocks a scanner path before Cloud Run sees it:

   ```sh
   curl -sI https://parlay.example.com/wp-login.php
   ```

   Expect an `HTTP/2 403` from Cloudflare. A `200` or a Cloud Run error page means the rule did not match.
