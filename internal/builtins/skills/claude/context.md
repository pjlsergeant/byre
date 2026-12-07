## MCP servers (claude)

byre hands Claude its MCP servers at launch (`--mcp-config
/etc/byre/mcp.json`); any servers in this box's own Claude state still
join them. New ones are added on the host as above. `claude mcp add` is
the wrong tool in this box: at user scope the server lands in this box's
Claude state, where byre can't list or remove it, and `-s project` writes
`.mcp.json` into the repo.
