# Edit several pages in one pass

Read this when a task rewrites or corrects several pages, such as a readability pass or a stale-fact refresh across a page set.

## 1. Export

1. Create an empty scratch directory and set `draft_dir` to its path.
2. Start the receiver: `python3 -I <skill-dir>/scripts/receive_files.py "$draft_dir" --origin https://<site>.atlassian.net &`.
3. In the tab, for each page, `GET /wiki/api/v2/pages/{id}?body-format=storage` and POST the body to `http://127.0.0.1:18933/<id>.orig.xhtml` with `targetAddressSpace: "local"`. Also POST a `meta.json` holding each page's title and `version.number`.
4. Stop the receiver. Copy each `<id>.orig.xhtml` to `<id>.xhtml`. Edit only the `.xhtml` copies.

For a pure fact audit, export rendered text instead: parse the storage body with `DOMParser` and post `textContent`. Reviewers then work from plain text.

## 2. Draft

- Write a brief that lists the confirmed stale statements per page with their current values, the writing rules, and the storage-format rules: well-formed XML, `<p>` inside cells and list items, keep every image, link and macro, title unchanged.
- Split pages between writers so no two edit the same file. Pages created by someone else get a minimal change, such as an info panel, unless the user asked for more.
- Run `python3 -I <skill-dir>/scripts/validate_storage.py "$draft_dir"` after each writer finishes. Every removal it reports needs a reason. Verify any new fact a writer introduced against its source.

## 3. Review

Run [docs-review](../../docs-review/SKILL.md) on every draft. Then build the side-by-side file below for the user.

Build one HTML file with the current page and the draft side by side. Render macros as plain HTML: code as `<pre>`, panels as boxes, images as `[image: name]` placeholders, page links as styled text. Save it in the work's review folder and link its path. Large reviews exceed chat render limits, so link the file instead of rendering it.

## 4. Publish

Serve the drafts and `meta.json` with `scripts/serve_files.py` from a directory that holds only those files. In one evaluate call, loop over the pages in a fixed order:

1. `GET /wiki/api/v2/pages/{id}` and compare `version.number` with `meta.json`. If they differ, skip the page and report it.
2. `PUT` the draft with `version.number + 1` and one shared version message, so the batch is easy to find in page history.
3. Record the status and new version.

Stop the server afterwards.

## 5. Verify

An evaluate call times out after about 15 seconds, so start long checks without awaiting them:

1. Start an async loop that loads each page in a hidden `iframe`, waits for `.ak-renderer-document`, and stores heading, table, image and error counts in `window.__chk`. When the loop finishes, append a marker element such as `#chk-done`.
2. Wait for the marker with the harness's wait-for-selector tool, then read `window.__chk`.

Confluence renders lazily. Before treating a low table or image count as a fault, open the page itself and scroll the content into view. User avatars and smart-link cards count as `<img>` but are not page attachments. To decide whether an image is really broken, compare the storage `ri:attachment` names with the page's attachment list.
