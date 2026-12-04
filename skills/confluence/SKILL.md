---
name: confluence
description: Read, create or update Confluence Cloud pages and attachments through a logged-in browser session and the Confluence REST API. Use when a task reads a Confluence page, publishes a new page, edits an existing one, or attaches files.
---

# Confluence

Drive Confluence Cloud through its REST API from inside a browser tab that is already logged in. The page's cookies authenticate the calls, so no API token is needed. Use the editor UI only when the API cannot do the job.

## Permissions

- Reading needs no approval.
- Creating, editing, moving or deleting a page, or adding an attachment, publishes to everyone with access to the space. Do it only when the user asked for that specific change in the current task. Approval of a draft is not approval to publish unless the user says so.
- Follow any workspace maintenance guide for the page set (ownership map, writing rules, what to leave out). Check the workspace context for one before drafting.
- Review every draft with [docs-review](../docs-review/SKILL.md) before showing or publishing it, including drafts a delegate wrote.
- Before editing a page, check who created it (`authorId` on the page, user names from `/wiki/rest/api/user?accountId=`). Tell the user before changing a page someone else created, and keep such changes minimal unless asked.
- Never put secrets, tokens, live customer or business IDs, private evidence, or local paths on a page or in an attachment. Check attachment contents before uploading.

## 1. Get a logged-in tab

Find the site, browser profile and parent page in the workspace context. Then open the page in a tab of your own, in the background, and keep the user's existing tabs untouched:

| Harness tool        | Open                                                                                      | Run JavaScript                                |
| ------------------- | ----------------------------------------------------------------------------------------- | --------------------------------------------- |
| T3 preview          | `preview_open` with the workspace's `profileId`, `reuseExistingTab: false`, `open: false` | `preview_evaluate` with your `tabId`          |
| agent-browser       | `agent-browser --session <name> --profile <path> open <url>`                              | `agent-browser --session <name> eval --stdin` |
| Chrome DevTools MCP | `new_page`                                                                                | `evaluate_script`                             |

Check the tab's URL and title. A redirect to `id.atlassian.com/login` means that profile is logged out. Try another listed profile or route, then ask the user to log in. Do not type credentials.

Close your tab when finished.

## 2. Call the API from the tab

Run `fetch` against relative paths (`/wiki/...`) so the call uses the tab's origin and cookies. For every write, set the `X-Atlassian-Token` header to `no-check`. Return compact JSON (IDs, status, version, titles), not whole bodies.

| Task                       | Request                                                                                                                          |
| -------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| Read a page                | `GET /wiki/api/v2/pages/{id}?body-format=storage` returns `title`, `spaceId`, `parentId`, `version.number`, `body.storage.value` |
| List children              | `GET /wiki/api/v2/pages/{id}/children?limit=50`                                                                                  |
| Find by title              | `GET /wiki/rest/api/content?spaceKey={KEY}&title={encoded title}`                                                                |
| Create a page              | `POST /wiki/api/v2/pages` with `{spaceId, parentId, status: "current", title, body: {representation: "storage", value}}`         |
| Update a page              | `PUT /wiki/api/v2/pages/{id}` with `{id, status: "current", title, body: {...}, version: {number: current + 1, message}}`        |
| Search                     | `GET /wiki/rest/api/content/search?cql=` with CQL such as `space=KEY and type=page and title ~ "upload"`                         |
| Read an old version        | `GET /wiki/api/v2/pages/{id}?body-format=storage&version={n}`                                                                    |
| Who edited                 | `GET /wiki/api/v2/pages/{id}/versions?limit=250` (each result has `authorId`); current user from `/wiki/rest/api/user/current`   |
| List attachments           | `GET /wiki/rest/api/content/{id}/child/attachment`                                                                               |
| Add or replace attachments | `PUT /wiki/rest/api/content/{id}/child/attachment` with `FormData`, one `file` field per file                                    |

Page bodies use Confluence storage format (XHTML). Wrap table cell and list item text in `<p>`. Code blocks use:

```html
<ac:structured-macro ac:name="code"><ac:parameter ac:name="language">bash</ac:parameter><ac:plain-text-body><![CDATA[command here]]></ac:plain-text-body></ac:structured-macro>
```

To pass a long body into the evaluate call without quoting problems, write it to a file, base64-encode it, and decode in the page with `new TextDecoder().decode(Uint8Array.from(atob(b64), c => c.charCodeAt(0)))`.

Evaluate calls have limits: results above about 64 KB fail, and a call times out after about 15 seconds.

- To move large data out of the tab (page sources, exported text, attachment bytes), POST it to `scripts/receive_files.py` on localhost instead of returning it.
- To view an existing image, download it the same way and open the saved file.
- For long checks, start the work without awaiting it, store results on `window`, append a marker element when done, and wait for that selector.

To remove a section, slice the storage body from its `<h2>` to the next `<h2>` and check that nothing else on the page links to its anchor.

## Confluence format checks

- Write each paragraph, heading and list item on one line. Confluence shows a line break inside text as a visible break.
- Put an anchor macro inside the heading it marks. A standalone anchor before a heading renders as a blank gap.

## 3. Write safely

- **Create:** look the title up first. If a page with that title already exists in the space, stop and report it instead of creating a second one.
- **Update:** read the page and its version immediately before saving. Send `version.number` as current + 1, so a concurrent edit makes the save fail instead of being overwritten. Change only what the task needs, and keep existing `local-id` attributes, links, images and attachments.
- **One write at a time.** If a write's outcome is unclear (timeout, network error, unreadable response), read the page or attachment list before retrying. Retry only a write that clearly did not happen, such as an HTTP 4xx with nothing stored.
- **Attachments:** do not add a `minorEdit` form field. With several files it fails with HTTP 400 ("same number of attachment files and minorEdits"). Name each file as readers should download it, for example `.json` rather than `.json.example`.

Rollback: every save adds a version to page history. Restore from the page's **Page history**, or fetch the old version's storage body and PUT it as a new version.

For changes across several pages (a refresh, an audit fix, a readability pass), follow [bulk-edit.md](references/bulk-edit.md): export, draft, validate with `scripts/validate_storage.py`, review side by side, publish with a version check, then verify.

## 4. Upload local files

Evaluate payloads are size-limited, and retyping a large file is error-prone. Serve the files from localhost and fetch them from the page instead:

```sh
python3 -I <skill-dir>/scripts/serve_files.py <dir-with-only-the-files> \
  --origin https://<site>.atlassian.net --port 18931 &
```

In the tab:

```js
const r = await fetch("http://127.0.0.1:18931/<file>", { targetAddressSpace: "local" });
fd.append("file", new Blob([await r.arrayBuffer()], { type: "<mime>" }), "<file>");
```

Copy only the files to upload into a fresh directory first; the server exposes every file in it except dotfiles. Stop the server as soon as the upload finishes.

## 5. Verify, then report

- Re-read the page: check the title, parent, version and that the storage body contains what you sent.
- Navigate the tab to the page and check the rendered headings, tables and code blocks with `innerText` or a snapshot. Confluence renders tables and images lazily, so scroll content into view before treating a low count as a fault. Avatars and smart-link cards are `<img>` elements but not page attachments.
- For attachments, download each one through the API in the tab, hash it with `crypto.subtle.digest("SHA-256", ...)`, and compare with `shasum -a 256` of the local file.
- Attaching a file does not show it on the page. Link every file readers need from the body with `<ac:link><ri:attachment ri:filename="name" /><ac:plain-text-link-body><![CDATA[name]]></ac:plain-text-link-body></ac:link>`, or embed images with `<ac:image>`. On the rendered page, confirm each file appears as a file chip (`[data-node-type="mediaInline"]` with the right `data-file-name`) or an image.

Report the page link, what changed, attachment names, the checks you ran, and anything left unchecked (for example, other pages that should link to the new one but were not edited).
