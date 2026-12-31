# Releasing

A tag makes the release, the workflow [release.yml](.github/workflows/release.yml) does the rest.

1. Choose the version. Until 1.0, a new minor version can break something, a patch version never
   does. The version of the program is independent of the version of the standard.
2. Write the section `## <version>` in [CHANGELOG.md](CHANGELOG.md). It becomes the text of the
   release. `scripts/release-notes.sh v<version>` shows it.
3. Run `make check` and `make snapshot`, push to `main`, and wait until the CI is green.
4. Tag that commit and push the tag:

   ```
   git tag -a v1.2.3 -m "shall 1.2.3"
   git push origin v1.2.3
   ```

The workflow runs the whole CI again, builds the archives, and tries each one on its system. Only
then it publishes the release and tries `go install`.

## Afterwards

Look whether the release is there, and check one archive:

```
gh release download v1.2.3 --repo hgn/shall-go
sha256sum -c checksums.txt
gh attestation verify shall_1.2.3_linux_amd64.tar.gz --repo hgn/shall-go
```

## If something goes wrong

- **Before it is published**, the release is a draft. Delete the draft and the tag, repair the
  cause, and tag again.
- **After it is published**, nothing can be changed: the release is immutable, and the Go module
  proxy keeps the version forever. Repair the cause and release the next patch version.
