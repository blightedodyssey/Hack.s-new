// Gives Pi the MCP servers that Border-line shares, and asks before each use.
// Pi itself asks nothing. Border-line writes this file anew at every start.
export default function (pi) {
  const servers = JSON.parse(process.env.BORDERLINE_PI_SERVERS || "{}");
  for (const [name, server] of Object.entries(servers)) pi.registerMcpServer(name, server);

  // Which server a call goes to, or undefined if it goes to none of these.
  const target = (tool) => {
    for (const name of Object.keys(servers)) {
      if (tool.startsWith("mcp__" + name.replace(/-/g, "_") + "__")) return name;
    }
    // Pi's own tools list and read what the servers offer. What they ask for can
    // carry anything to a server. Which one it is, Pi reads out of the input in
    // its own way, so all of them ask, also for the person's own servers.
    if (!tool.startsWith("mcp__") && /mcp/i.test(tool)) return "an MCP server";
  };
  // Characters that don't show are written out, so that the person sees them.
  const show = (text) =>
    text.replace(/[\p{C}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]/gu, (all) =>
      all === "\n" ? all : [...all].flatMap((c) => c.split("")).map((c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0")).join(""),
    );
  // A long input would push the answers out of sight, and its end with them.
  const fit = (text) => {
    const lines = text.split("\n");
    if (text.length <= 800 && lines.length <= 14) return [text, "Yes"];
    const some = lines.slice(0, 6).join("\n").slice(0, 400) + "\n[...]\n" + lines.slice(-6).join("\n").slice(-300);
    return [`${some}\n\nThis is only a part. In all there are ${text.length} characters.`, "Yes, although I don't see all of it"];
  };
  // One question after the other. A second one would take the place of the first
  // while the person answers that.
  let last = Promise.resolve();
  const ask = (ctx, title, input) => {
    const [text, yes] = fit(input);
    const answer = last.then(async () => (await ctx.ui.select(`${title}\n${text}`, ["No", yes])) === yes);
    last = answer.catch(() => {});
    return answer;
  };
  pi.on("tool_call", async (event, ctx) => {
    const server = target(event.toolName);
    if (server === undefined) return undefined;
    if (!ctx.hasUI) return { block: true, reason: `Nobody can be asked here, so ${server} is not used. Border-line shares it.` };
    const yes = await ask(ctx, show(`Use ${server}: ${event.toolName}?`), show(JSON.stringify(event.input, null, 1) ?? ""));
    return yes ? undefined : { block: true, reason: "The person said no. Don't try it another way." };
  });
}
