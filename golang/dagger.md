## Description

This module provides CI/CD functions for Go projects:

- **Build**: Cross-compile Go binaries for multiple OS/arch
- **Test**: Run tests with coverage output
- **Lint**: Run golangci-lint
- **Format**: Format Go source code
- **Vulncheck**: Scan for known vulnerabilities with govulncheck

## Usage

**All the pipeline (lint, vulncheck, test, format, build)**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . ci
```

**Build only**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . build
```

**Test only**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . test
```

**Lint only**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . lint
```

**Format**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . format
```

**Vuln check**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . vulncheck
```

**Bench**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . bench
```

**Debug**
```bash
dagger api call -m 'github.com/disaster37/dagger-library-go/golang@3.0.0' --src . debug up
```