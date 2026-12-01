# Contribute

PR are alway welcome here.

## Local test

### Test SDK sub module

**Display current version**:
```bash
dagger api call -m "./operator-sdk" sdk version
```

**Init operator sdk project**:

```bash
dagger api call --src /tmp/test sdk run --cmd "init --domain example.com --repo github.com/example/memcached-operator" export --path /tmp/test
```

