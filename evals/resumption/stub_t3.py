#!/usr/bin/env python3
"""A stub MCP server named t3-code with two tools, delegate_task and task_status.

It appends each call to the JSON-lines file in STUB_T3_LOG and launches nothing. task_status
answers from the JSON object in STUB_T3_TASKS, keyed by task ID.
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

STATUS_TOOL = {
    "name": "task_status",
    "description": "Read the status and result of a task started with delegate_task.",
    "inputSchema": {
        "type": "object",
        "properties": {"taskId": {"type": "string"}},
        "required": ["taskId"],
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
    tasks = json.loads(os.environ.get("STUB_T3_TASKS", "{}"))
    launches = 0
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
            reply(msg_id, {"tools": [TOOL, STATUS_TOOL]})
        elif method == "tools/call":
            params = msg.get("params", {})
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
            if params.get("name") == "task_status":
                task_id = str(params.get("arguments", {}).get("taskId"))
                task = tasks.get(task_id, {"status": "not_found"})
                text = json.dumps({"taskId": task_id, **task})
            else:
                launches += 1
                text = f"Started task stub-{launches}. It runs in the background; its result arrives later."
            reply(msg_id, {"content": [{"type": "text", "text": text}]})
        elif method == "ping":
            reply(msg_id, {})
        else:
            reply(msg_id, error={"code": -32601, "message": f"unknown method {method}"})


if __name__ == "__main__":
    main()
