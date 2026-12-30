# Third-party work

- **Infinite Noise TRNG** by Bill Cox, Manuel Domke and contributors: the USB protocol and health check are ported from <https://github.com/leetronics/infnoise> (CC0 1.0, public domain).
- **TrueRNG** by ubld.it: the USB identifier and the use of DTR come from the maker's published tools, <https://github.com/euler357/TrueRNG>. No code was copied.
- **SP800-90B_EntropyAssessment** by NIST: the estimators follow <https://github.com/usnistgov/SP800-90B_EntropyAssessment>. This project is an independent implementation in Go, modified from that reference. NIST does not endorse it.
- **golang.org/x/sys** and the **Go standard library**, compiled into the program. Copyright 2009 The Go Authors, BSD 3-Clause licence: <https://go.dev/LICENSE>.
- **Alfa Slab One** font (`ui/static/display.woff2`). Copyright 2016 The Alfa Slab One Project Authors, SIL Open Font License 1.1: [`ui/static/OFL.txt`](ui/static/OFL.txt).
- **FTDI D2XX driver**: not included. Windows Update or FTDI provides it.
