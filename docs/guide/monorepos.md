# Monorepos

Shipyard versions every package in a repository independently, and can bump dependents for you.

## Declare the packages

```yaml
packages:
  - name: web
    path: apps/web
    ecosystem: npm
  - name: api
    path: services/api
    ecosystem: go
  - name: shared-types
    path: packages/types
    ecosystem: npm

templates:
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
```

`shipyard init` detects packages for you and writes a per-package tag template like the one above.

::: warning Give each package its own tag
With more than one package, the tag template must include the package name. Otherwise two packages released together would both try to create `v1.2.0`.
:::

## Consignments for several packages

One consignment can name several packages:

```sh
shipyard add -p web -p shared-types -t minor -s "Add order status to the API types"
```

## Dependencies

```yaml
  - name: web
    path: apps/web
    ecosystem: npm
    dependencies:
      - package: shared-types
        strategy: linked
```

With `linked`, a bump to `shared-types` bumps `web` with the same change type. `bumpMapping` changes that, for example to turn a dependency's `major` into a `minor` for the dependent:

```yaml
    dependencies:
      - package: shared-types
        strategy: linked
        bumpMapping:
          major: minor
```

With `fixed`, `web` is not bumped when `shared-types` is; you add a consignment for `web` yourself if it needs a release.

If a dependent has its own consignment in the same release, its own change type is used instead of the propagated one.

`shipyard status` shows bumps that came from propagation, so you can check before you run `version`.

## Releasing some packages only

```sh
shipyard version --package api
```

Consignments for other packages stay pending.

## Examples

- [Basic monorepo](/guide/examples#monorepo-basic)
- [Monorepo with dependencies](/guide/examples#monorepo-with-dependencies)
- [Mixed ecosystems](/guide/examples#monorepo-mixed-ecosystems)
