# Who wins for each of many option paths, in one evaluation: the effective
# value, the winning definitions (file + value) and their priority, so gennix
# can show "effective vs yours". paths: JSON list of attribute paths (lists, so
# keys may contain dots). userFiles: JSON list of the configuration's own files.
{ sys, pathsJSON, userFilesJSON ? "[]" }:
let
  nixos = sys;
  userFiles = builtins.fromJSON userFilesJSON;
  lib = nixos.pkgs.lib;
  safe = v: let r = builtins.tryEval (lib.generators.toPretty { multiline = false; } v); in if r.success then r.value else null;
  ok = v: (builtins.tryEval (builtins.deepSeq v true)).success;

  # longest prefix of `path` that is an option inside the option tree `opts`
  findIn = opts: path:
    let go = n: if n == 0 then null else
          let o = lib.attrByPath (lib.take n path) null opts; in
          if lib.isOption o then { o = o; rest = lib.drop n path; } else go (n - 1);
    in go (builtins.length path);

  # descend through submodules / attrsOf / nullOr using valueMeta (nixpkgs >= 25.11)
  walkMeta = meta: rest:
    if rest == [ ] then null
    else if meta ? configuration then findIn meta.configuration.options rest
    else if meta ? attrs && meta.attrs ? ${builtins.head rest} then walkMeta meta.attrs.${builtins.head rest} (builtins.tail rest)
    else null;
  descend = hit:
    let r = builtins.tryEval (let n = walkMeta hit.o.valueMeta hit.rest; in builtins.seq n n);
        next = if r.success then r.value else null;
    in if next == null then hit else descend next;

  desc = o: let d = o.description or ""; in if builtins.isString d then d else d.text or "";
  aliasOf = o: let m = builtins.match "Alias of [{]option[}]`([^`]*)`[.]" (desc o); in if m == null then null else builtins.head m;

  one = path:
    let top = findIn nixos.options path; in
    if top == null then { found = false; } else
    let hit = descend top; o = hit.o; files = map toString o.files; prio = o.highestPrio; in {
      found = true;
      option = lib.showOption o.loc;   # loc of the deepest option, e.g. services.openssh.settings.PermitRootLogin
      rest = hit.rest;                 # remaining path below that option (value-level, e.g. attrsOf leaf)
      type = o.type.description or "";
      typeName = o.type.name or "";
      visible = o.visible or true;
      readOnly = o.readOnly or false;
      internal = o.internal or false;
      aliasOf = aliasOf o;
      removed = (o.visible or true) == false && aliasOf o == null && !(ok o.value);
      isDefined = o.isDefined;
      highestPrio = prio;              # 9999 = undefined, 1500 = option default only, 1000 = mkDefault, 100 = plain, 50 = mkForce
      winners = map (d: { file = toString d.file; value = safe d.value; }) o.definitionsWithLocations;
      userWins = builtins.any (f: builtins.any (u: lib.hasSuffix u f) userFiles) files;
      nWinners = builtins.length files;
      value = safe o.value;
      default = if o ? default then safe o.default else null;
      # can a plain (prio 100) definition from the user take effect without mkForce?
      plainWouldLose = prio < 100;
    };
  cfg = nixos.config;
  strict = v: let r = builtins.tryEval (builtins.deepSeq v v); in if r.success then r.value else null;
in {
  options = map one (builtins.fromJSON pathsJSON);
  warnings = strict cfg.warnings;
  failedAssertions = strict (map (a: a.message) (lib.filter (a: !a.assertion) cfg.assertions));
}
