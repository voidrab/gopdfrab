# Workflows waiting to be moved

`release.yml` and `packaging.yml` belong in `.github/workflows/`. They were
pushed here because the token that pushed this branch may not change
workflow files. Move them with credentials that may, and delete this file:

```bash
git mv packaging/workflows/release.yml packaging/workflows/packaging.yml .github/workflows/
git rm packaging/workflows/README.md
git commit -m "Move the release workflows into .github/workflows"
git push
```
