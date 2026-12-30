# infnoise-wheel

Una ruleta de la fortuna para Windows cuyos ganadores se sortean con un generador aleatorio por hardware USB: [Infinite Noise TRNG](https://github.com/leetronics/infnoise) o [TrueRNG v3](https://ubld.it/truerng_v3).

[English](../README.md) · [Français](README.fr.md)

## Empezar

1. Conecta la llave. Un TrueRNG aparece como puerto COM; si no, instala el [controlador del fabricante](https://ubld.it/products/support/truerng-install-guide). Para una llave Infinite Noise, Windows Update instala el controlador de FTDI, que incluye `ftd2xx.dll`. Si no lo hace, descarga el controlador D2XX de [FTDI](https://ftdichip.com/drivers/d2xx-drivers/).
2. Descarga `wheel.exe` de la página de versiones y ejecútalo. No está firmado, así que Windows puede pedir confirmación. Compara antes el archivo con `wheel.exe.sha256`.
3. Abre la dirección de administración que aparece en la ventana (`http://127.0.0.1:8081/`) y escribe el código de instalación («Setup code») que aparece al lado.

La ruleta pública está en `http://127.0.0.1:8080/`.

### Como servicio de Windows

En un terminal abierto con «Ejecutar como administrador»:

```powershell
.\wheel.exe install --public-port 8080 --admin-port 8081
```

El servicio arranca con Windows, con la cuenta LocalService, que tiene pocos permisos. `wheel uninstall` lo elimina y conserva tus datos en `C:\ProgramData\InfnoiseWheel`.

Los puertos también se cambian en la página de administración, sin reiniciar. Para publicar la ruleta, consulta [proxy inverso](reverse-proxy.md) (en inglés).

Contraseña olvidada: `wheel reset-password` y reinicia la ruleta.

## El azar

- Los bits de la llave pasan pruebas de salud continuas y luego se blanquean con SHA3-512. Cada nombre tiene exactamente la misma probabilidad.
- Si la llave falta o falla, el sorteo usa el generador de Windows, y el ganador queda **marcado** como no sorteado por el TRNG. Dos opciones, desactivadas al inicio, cambian esto: rechazar todo sorteo sin una llave en buen estado, o no indicar nada en la página pública. La página de administración y la exportación siempre conservan el origen real.
- La prueba NIST SP 800-90B analiza 1 000 000 de bits sin procesar con diez estimadores. «Superada» significa que la estimación más baja alcanza el nivel requerido (0,3 bits por bit sin procesar al inicio) y que la llave está en buen estado.
- Un TrueRNG procesa sus bits antes de enviarlos: la prueba cubre entonces su salida y no puede demostrar la calidad de la fuente de ruido.

**Es una autoevaluación, no una certificación del NIST.** No incluye las pruebas de reinicio. Los detalles están en el [README en inglés](../README.md#the-nist-assessment).
