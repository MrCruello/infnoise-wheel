# infnoise-wheel

A wheel of fortune for Windows whose winners are drawn by an [Infinite Noise TRNG](https://github.com/leetronics/infnoise), a USB hardware random generator.

[Français](docs/README.fr.md) · [Español](docs/README.es.md)

- **Two ports:** the public page only shows the wheel and the winners. Administration is on its own port, behind a password.
- **Live:** every open public page spins together and lands on the same winner.
- **Optional removal** of each winner on the next round.
- **English, French and Spanish.**
- **One file**, run in a window or as a Windows service, behind the reverse proxy of your choice.
- **Optional public proof:** the result of a NIST SP 800-90B entropy assessment of your key.

## Start

1. Plug in the key. Windows Update installs FTDI's driver, which provides `ftd2xx.dll`. If it does not, get the D2XX driver from [FTDI](https://ftdichip.com/drivers/d2xx-drivers/).
2. Download `wheel.exe` from the releases page and run it. It is not code-signed, so Windows may ask you to confirm; compare the file with `wheel.exe.sha256` first.
3. Open the administration address shown in the window (`http://127.0.0.1:8081/`) and enter the setup code shown beside it.

The public wheel is at `http://127.0.0.1:8080/`.

### As a service

In a terminal opened with "Run as administrator":

```powershell
.\wheel.exe install --public-port 8080 --admin-port 8081
```

The service starts with Windows under the low-privilege LocalService account. `wheel uninstall` removes it and keeps your data in `C:\ProgramData\InfnoiseWheel`. Installing a newer version over it updates it.

| Command | |
|---|---|
| `wheel` | run in this window |
| `wheel install`, `uninstall`, `start`, `stop` | manage the service |
| `wheel reset-password` | new setup code at the next start |
| `wheel --help` | every option |

Ports can also be changed on the administration page, without a restart. To publish the wheel, see [reverse proxy](docs/reverse-proxy.md).

## How a winner is drawn

1. The key's raw bits go through the health check of the Infinite Noise project and the two continuous health tests of SP 800-90B section 4.4.
2. SHA3-512 whitens them. Each 256-bit output takes in 1024 bits of measured entropy.
3. The winner's position comes from rejection sampling, so every name has exactly the same chance.
4. The server decides before the wheel moves. The animation only shows the result, and its details reach the browser when the spin starts.

If the key is missing or fails a check, the draw uses the Windows cryptographic generator, and that winner is **permanently marked** as not drawn by the TRNG on both pages.

## The NIST assessment

"Run the test" collects 1,000,000 consecutive raw bits and applies the ten non-IID estimators of [SP 800-90B](https://csrc.nist.gov/pubs/sp/800/90/b/final) section 6.3. The lowest is the result. Automated tests compare every estimator with [NIST's own tool](https://github.com/usnistgov/SP800-90B_EntropyAssessment).

SP 800-90B measures entropy; it does not define a pass mark. Here "Passed" means that the result reaches the required level and that the key is connected and healthy.

The default level is 0.3 bits per raw bit. The circuit yields about 0.86 in theory, but the compression estimator is pessimistic about correlated bits and gives about 0.38 even for a perfect model of the circuit. At 0.3, each 256-bit output still takes in more than the 320 bits SP 800-90C asks for.

**This is a self-assessment, not a certification by NIST.** It leaves out the restart tests, which need 1000 restarts of the key. The page asks for a new test after 90 days or when another key is used.

## Limits

- The USB code is tested in CI against a stand-in driver, not a physical key.
- The program proves to viewers what it does, not that nobody altered it. For high stakes, have an independent person watch the draw and the computer.
- Check the rules on prize draws where you live.

## Build

Go 1.26 or later:

```bash
GOOS=windows go build -o wheel.exe ./cmd/wheel
go test ./...
```

`wheel --simulate` replaces the key with a software model for development. Everything it draws is labelled as simulated.

[MIT licence](LICENSE) · [Third-party work](THIRD_PARTY.md)
