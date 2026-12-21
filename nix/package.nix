{
  lib,
  buildGoModule,
  stdenv,
  bun,
  nodejs,
  fetchFromGitHub,
  version ? "26.12.21-alpha-13",
  # Named `source`, not `src`: callPackage would otherwise fill it from
  # the (renamed, throwing) nixpkgs `src` attribute.
  source ? null,
}:
let
  # Default to the tagged release source; the flake passes `src = self`
  # so local builds track the working tree.
  releasedSrc = fetchFromGitHub {
    owner = "fyom-org";
    repo = "fyom";
    rev = "v${version}";
    hash = lib.fakeHash; # filled for the v26.12.21-alpha-13 tag below
  };
  effectiveSrc = if source != null then source else releasedSrc;

  # Frontend dependencies as a fixed-output derivation: FOD builders may
  # use the network even in the sandbox, so the SPA build itself stays
  # fully offline. Re-hash after bun.lock changes.
  bunDeps = stdenv.mkDerivation {
    pname = "fyom-bun-deps";
    inherit version;
    src = effectiveSrc;

    nativeBuildInputs = [ bun ];

    # Keep upstream shebangs untouched: rewritten store-path shebangs
    # are forbidden in fixed-output derivations (the frontend build
    # patches its own copy instead).
    dontPatchShebangs = true;

    outputHashMode = "recursive";
    outputHash = "sha256-fxOSoYFzY+UcM52Sqnp8clD3h2pZVxdvMY1hI5gghto=";

    buildPhase = ''
      runHook preBuild
      if [ -d frontend ]; then cd frontend; fi
      export HOME=$TMPDIR
      # --ignore-scripts: lifecycle hooks (husky) need /usr/bin/env,
      # which the sandbox does not provide; none are needed to build.
      bun install --frozen-lockfile --backend=copy --ignore-scripts
      runHook postBuild
    '';

    installPhase = ''
      runHook preInstall
      cp -r node_modules $out
      runHook postInstall
    '';
  };

  # The SPA is built with bun and embedded via frontend/embed.go
  # (//go:embed all:dist).
  fyomFrontend = stdenv.mkDerivation {
    pname = "fyom-frontend";
    inherit version;
    src = effectiveSrc;

    nativeBuildInputs = [ nodejs ];

    buildPhase = ''
      runHook preBuild
      if [ -d frontend ]; then cd frontend; fi
      cp -r ${bunDeps} node_modules
      chmod -R u+w node_modules
      # package.json "build" is `tsc && vite build`; invoke the .bin
      # entry points through node directly (their shebangs point at
      # /usr/bin/env, which the sandbox does not provide).
      node ./node_modules/.bin/tsc
      node ./node_modules/.bin/vite build
      runHook postBuild
    '';

    installPhase = ''
      runHook preInstall
      cp -r dist $out
      runHook postInstall
    '';
  };
in
buildGoModule {
  pname = "fyom";
  inherit version;
  src = effectiveSrc;

  vendorHash = "sha256-tuQc1o2SRX+EkP860IzxhvrlnRwVDjuQPJcPNmmNjPA=";

  # The Taskfile builds with CGO_ENABLED=0 (pure-Go SQLite via modernc).
  env.CGO_ENABLED = "0";

  ldflags = [
    "-s"
    "-w"
    "-X github.com/fyom-org/fyom/internal/version.Version=${version}"
  ];

  subPackages = [ "cmd/fyom" ];

  preBuild = ''
    mkdir -p frontend/dist
    cp -r ${fyomFrontend}/. frontend/dist/
  '';

  meta = with lib; {
    description = "Personal media library server with embedded web UI";
    homepage = "https://github.com/fyom-org/fyom";
    license = licenses.gpl3Only;
    mainProgram = "fyom";
    platforms = platforms.linux ++ platforms.darwin;
    maintainers = [
      {
        github = "yonzilch";
        name = "yonzilch";
      }
    ];
  };
}
