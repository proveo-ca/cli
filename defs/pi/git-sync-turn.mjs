// SPEC: _spec/defs/pi/pi-harness.puml, _spec/packages/lib/git-sync-turn.puml
export default function gitSync(pi) {
  pi.on("agent_settled", async (event, ctx) => {
    if (event.aborted) return;
    const result = await pi.exec("bash", ["/opt/proveo/hooks/git-sync-turn.sh"], {
      cwd: ctx.cwd,
    });
    if (result.stderr.trim()) ctx.ui.notify(result.stderr.trim(), "warning");
  });
}
