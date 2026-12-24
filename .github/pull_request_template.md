## Summary

<!-- Describe what this PR changes and why. -->

## Type of Change

- [ ] Bug fix
- [ ] New feature (Workplace Governance / DCIM / Device Model Hub)
- [ ] Hardware catalog YAML addition/update (`catalog/profiles/*.yaml`)
- [ ] Documentation / CI / Deployment

## Verification Checklist

- [ ] Backend: `gofmt -l .`, `go vet ./...`, `go test -count=1 -race ./...`
- [ ] Frontend: `npm run lint`, `npx vitest run`, `npx tsc --noEmit && npm run build`
- [ ] No secrets, tokens, or personal data committed
- [ ] Screenshots attached (for visible UI changes)
