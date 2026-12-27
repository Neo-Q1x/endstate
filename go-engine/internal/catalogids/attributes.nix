# Says for each attribute whether nixpkgs has it, and what it is. It builds and installs nothing.
{ flakeRef, attributesJSON }:
{
  result =
  let
    source = builtins.getFlake flakeRef;
    packages = allowAliases: import source.outPath {
      system = "x86_64-linux";
      overlays = [];
      config = { allowUnfree = true; inherit allowAliases; };
    };
    withAliases = packages true;
    withoutAliases = packages false;
    lib = withoutAliases.lib;
    path = lib.splitString ".";
    # An attribute that is only an error text, such as "removed, use another one", is no package.
    try = default: value:
      let tried = builtins.tryEval (builtins.deepSeq value value);
      in if tried.success then tried.value else default;
    package = set: attribute:
      let tried = builtins.tryEval (lib.attrByPath (path attribute) null set);
      in if tried.success && try false (lib.isDerivation tried.value) then tried.value else null;
    describe = attribute:
      let
        own = package withoutAliases attribute;
        pkg = if own != null then own else package withAliases attribute;
        meta = pkg.meta or {};
      in
      if pkg == null then { exists = false; }
      else {
        exists = true;
        alias = own == null;
        broken = try false (meta.broken or false);
        unsafe = try false ((meta.knownVulnerabilities or []) != []);
        name = try "" (pkg.pname or (lib.getName pkg));
        program = try "" (meta.mainProgram or "");
        version = try "" (pkg.version or "");
        homepage = try [] (lib.toList (meta.homepage or []));
      };
  in
  lib.genAttrs (builtins.fromJSON attributesJSON) describe;
}
