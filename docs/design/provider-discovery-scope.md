# Provider Discovery Scope

The settings file can limit which agent providers Dinah offers and where it looks for their programs. The limit exists so that a test host, or any controlled installation, can say "look only here" and know that nothing else on the computer is searched, started or contacted.

## The Setting

The key `providerDiscovery` is read from the settings file. It has no control in Settings, because a new control needs an approved mockup first.

```json
{ "providerDiscovery": { "folders": ["C:/Fixture/bin"], "providers": ["codex", "ollama"] } }
```

Table 1 gives the three cases and what each does.

**Table 1** *Meaning of the providerDiscovery Key*

| Case | Providers offered | Where programs are searched |
| --- | --- | --- |
| Key absent | Every provider | The usual search: the process's search path, the account's current search path, the install folders and, for a missing Devin, the registry's list of installed programs |
| Key present with folders and providers | Only the listed providers | Only the listed absolute folders |
| Key present with no folders or no providers (including `{}`) | None, or only the listed ones | Nothing, or only the listed folders. There is no fallback to the usual search |

*Note.* A missing `folders` or `providers` list inside a present key is the same as an empty list. A folder that is not absolute is ignored. A JSON `null` is the same as an absent key.

## What a Present Key Excludes

While the key is present, Dinah does not read the process's search path, the account's current search path, the install folders under the local application data, application data and program files, or the registry. It starts nothing found outside the listed folders, so Devin's version and protocol checks run only on a `devin` program inside them.

A provider that is not listed is refused before any search, probe or network request. Its row in the provider list has the status `disabled`, which the page shows as "Not Enabled", and it is neither installed nor available. This covers starting a chat, the connection check and the single-provider lookup used when a chat starts. Ollama has no program to find, only an address, so the rule is the same: an unlisted Ollama is never asked anything, including the memory reading and the list of installed models for the judge. A listed Ollama is probed at the address that Ollama's own `OLLAMA_HOST` variable gives, and a controlled host points that variable at a local stand-in.

## Explicit Program Choices

A program chosen in Settings or in `providerExecutables` is still checked without being started. Under a present key it must also lie inside one of the listed folders, compared after following links on both sides. A program outside them cannot be saved, and one that was saved earlier is reported as an invalid path and not used. An explicit choice therefore cannot reach outside the limit.

## How It Is Passed

The setting is read once per lookup and passed to each search as a parameter, a `*agents.Scope` that is nil when the key is absent. No package holds the setting, so tests that run at the same time share nothing. `agents.FindExecutableScoped` and `agents.FindDevinScoped` take the scope. `FindExecutable` and `FindDevin` are the nil case.

## Tests

`internal/agents/scope_test.go` shows that a scoped search lists only its folders, that an empty scope finds nothing although the process's search path and the install folders hold a program of that name, that the account's search path is read by the usual search and never by a scoped one, that Devin's checks never start a program outside the folders, and that an empty scope starts nothing.

`cmd/dinah-desktop/provider_discovery_test.go` shows the three cases of Table 1 from the settings file, that an unlisted provider is refused before its module runs, that a present empty key searches nothing even through the single-provider lookup, that the registry is not read under a scope, that an explicit choice cannot leave the folders, and that an unlisted Ollama receives no request from the search or the memory reading while a listed one reaches a local stand-in.

## Limits

The key limits what Dinah searches for and contacts for providers. It does not sandbox a provider program that is already running, and it does not change which files an agent may read. It does not cover the terminal's shell lookup or the command program that hooks use. Existing settings files have no such key and behave as before.
