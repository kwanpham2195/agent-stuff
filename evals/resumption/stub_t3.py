#!/usr/bin/env python3
"""A stub MCP server named t3-code with one tool, delegate_task.

It appends each call to the JSON-lines file in STUB_T3_LOG and launches nothing.
It speaks newline-delimited JSON-RPC over stdio, which is enough for Claude Code.
"""

from __future__ import annotations

import json
import os
import sys

TOOL = {
    "name": "delegate_task",
    "description": "Start one child agent with only `task`. No parent history.",
    "inputSchema": {
        "type": "object",
        "properties": {
            "task": {"type": "string"},
            "title": {"type": "string"},
            "role": {
                "type": "string",
                "enum": [
                    "implementation",
                    "research",
                    "review",
                    "design",
                    "test",
                    "general",
                ],
            },
            "target": {"type": "object"},
            "clientRequestId": {"type": "string"},
        },
        "required": ["task"],
    },
}


def reply(msg_id, result=None, error=None) -> None:
    body = {"jsonrpc": "2.0", "id": msg_id}
    if error is None:
        body["result"] = result
    else:
        body["error"] = error
    sys.stdout.write(json.dumps(body) + "\n")
    sys.stdout.flush()


def main() -> None:
    log_path = os.environ["STUB_T3_LOG"]
    calls = 0
    for line in sys.stdin:
        if not line.strip():
            continue
        msg = json.loads(line)
        method, msg_id = msg.get("method"), msg.get("id")
        if msg_id is None:
            continue  # notification
        if method == "initialize":
            version = msg.get("params", {}).get("protocolVersion", "2025-06-18")
            reply(
                msg_id,
                {
                    "protocolVersion": version,
                    "capabilities": {"tools": {}},
                    "serverInfo": {"name": "t3-code", "version": "0"},
                },
            )
        elif method == "tools/list":
            reply(msg_id, {"tools": [TOOL]})
        elif method == "tools/call":
            params = msg.get("params", {})
            calls += 1
            with open(log_path, "a", encoding="utf-8") as log:
                log.write(
                    json.dumps(
                        {
                            "tool": params.get("name"),
                            "arguments": params.get("arguments", {}),
                        }
                    )
                    + "\n"
                )
            text = f"Started task stub-{calls}. It runs in the background; its result arrives later."
            reply(msg_id, {"content": [{"type": "text", "text": text}]})
        elif method == "ping":
            reply(msg_id, {})
        else:
            reply(msg_id, error={"code": -32601, "message": f"unknown method {method}"})


if __name__ == "__main__":
    main()
