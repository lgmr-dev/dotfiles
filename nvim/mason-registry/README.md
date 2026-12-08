# Mason registry snapshot

`registry.json` is the unchanged compiled registry of
[mason-org/mason-registry](https://github.com/mason-org/mason-registry) at the
release in `lock.json`. It is distributed under the upstream
[Apache 2.0 license](../../LICENSES/mason-registry-Apache-2.0.txt) (upstream
license Git blob `dd5b3a58aa1849f452abc9b5cd1638dc71a5e482`).

Do not edit `registry.json`. To update it, put the new release and its two
SHA-256 values in `lock.json`, then run from the repository root:

```sh
python3 scripts/update-mason-registry.py
```

The snapshot fixes the version of each Mason tool in
`nvim/lua/util/mason_tools.lua`. It does not fix the dependencies that the
package manager of a tool resolves, so two builds can differ.
