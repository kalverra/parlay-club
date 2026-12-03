## Commit

Wire sandbox drawer into groups and update docs

The in-app sandbox control drawer was omitted on the groups and join screens because those handlers built `webui.Page` without the sandbox chrome callback, breaking in-place navigation when following the outsider invite link. Two sandbox documentation passages also still described the older synthetic Week 9 scores and single-game fixture set instead of the real Week 9 derivation and five-game coverage.
