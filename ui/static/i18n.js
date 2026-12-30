// Texts of both pages, in English, French and Spanish.
const texts = {
  en: {
    wheel: "Wheel of fortune", language: "Language", noNames: "No names on the wheel yet",
    ready: "{n} names on the wheel", readyOne: "1 name on the wheel", spinning: "Drawing…", winner: "Winner",
    winners: "Winners", noWinners: "The winners will appear here.", round: "Round {n}",
    offline: "Connection lost. Trying again…",
    source_trng: "Hardware random", source_fallback: "Not drawn by the TRNG: computer generator", source_simulated: "Simulated: test only",
    next_trng: "Draws use a hardware random generator: {key}.",
    next_fallback: "The hardware generator is unavailable. The next draw would use the computer's own generator.",
    next_none: "The hardware generator is unavailable. Draws are paused until it is back.",
    next_simulated: "Test mode: the random generator is simulated.",
    nist: "NIST SP 800-90B entropy assessment",
    v_passed: "Passed", v_failed: "Not passed", v_untested: "Not tested yet", v_simulated: "Simulated generator, not valid",
    v_inactive: "Generator not connected", v_outdated: "New test needed",
    measured: "Measured min-entropy", required: "Required", perBit: "{n} bits per raw bit", perBitOut: "{n} bits per output bit", samples: "Raw bits tested", samplesOut: "Output bits tested", tested: "Date",
    nistNote: "Self-assessment with the ten estimators of SP 800-90B section 6.3, on raw bits taken before any processing. “Passed” means that the lowest estimate reaches the required level and the generator's health tests pass. The restart tests are not included. This is not a certification by NIST.",
    nistNoteOut: "Self-assessment with the ten estimators of SP 800-90B section 6.3. This key processes its bits before sending them, so the test covers its output, not its raw noise: the result cannot prove the quality of the noise source. “Passed” means that the lowest estimate reaches the required level and the generator's health tests pass. The restart tests are not included. This is not a certification by NIST.",

    admin: "Administration", setupTitle: "Create the administrator password", setupHelp: "Enter the setup code. It is shown when the wheel starts, and saved in setup-code.txt in the data folder.",
    setupCode: "Setup code", password: "Password", newPassword: "New password", passwordHelp: "At least 10 characters.", create: "Create password",
    signIn: "Sign in", signOut: "Sign out",
    draw: "Draw", spin: "Spin the wheel", spinHelp: "Every open public page spins at the same time.", saveFirst: "Save the list before spinning.",
    autoRemove: "Remove the winner on the next round", autoRemoveHelp: "The name stays visible until you spin again.", pending: "{name} will leave the wheel on the next spin.",
    names: "Names", namesHelp: "One name per line. A name written twice has two chances.", saveNames: "Save list", import: "Import a file", undo: "Discard changes", count: "{n} names", countOne: "1 name", unsaved: "Not saved",
    export: "Export (CSV)", clear: "Clear winners", clearSure: "Clear all winners and restart at round 1?", cancel: "Cancel",
    generator: "Random generator", key_missing: "Not connected", key_warming: "Checking the key…", key_healthy: "Healthy", key_unhealthy: "Health check failed",
    serial: "Serial number", entropy: "Measured entropy", expected: "expected {n}", failures: "Health failures since start",
    runNist: "Run the test", nistRunning_collect: "Collecting bits: {n}%", nistRunning_analyse: "Analysing: {n} of {total}", nistFailed: "The last test stopped: {error}",
    showNist: "Show the result on the public page", threshold: "Required min-entropy per bit", thresholdHelp: "A perfect Infinite Noise circuit scores about 0.38 with NIST's strictest estimator. Ideal TrueRNG output scores about 0.85. Default: 0.3.",
    withoutKey: "Without a healthy key", requireKey: "Never draw with the computer's generator", requireKeyHelp: "The wheel cannot be spun until a healthy key is connected.", hideFallback: "Do not show the public when the computer's generator was used", hideFallbackHelp: "Those winners have no label on the public page. This page and the export still show the real source.", hidden: "The public page does not say so.",
    keyType: "Key type", keyAuto: "Automatic", key: "Key",
    estimators: "Result of each estimator", estimator: "Estimator", result: "Result",
    e_mcv: "Most common value", e_collision: "Collision", e_markov: "Markov", e_compression: "Compression", e_tuple: "t-tuple", e_lrs: "Longest repeated substring", e_multimcw: "Most common in window", e_lag: "Lag", e_multimmc: "Markov model with counting", e_lz78y: "LZ78Y",
    settings: "Settings", display: "Display", title: "Title", defaultLanguage: "Default language", auto: "Visitor's browser", seconds: "Spin duration (seconds)",
    network: "Network", publicPort: "Public port", adminPort: "Administration port", publicAddr: "Public listening address", adminAddr: "Administration listening address", addrHelp: "127.0.0.1 if the proxy runs on this computer, 0.0.0.0 for any computer.",
    publicBase: "Public base path", adminBase: "Administration base path", baseHelp: "Only if the proxy serves the page under a path, such as /wheel.",
    proxies: "Trusted proxies", proxiesHelp: "One address or network per line. X-Forwarded headers from anyone else are ignored.", keySerial: "Key serial number", keySerialHelp: "Leave empty to find the key automatically. For a TrueRNG, a COM port such as COM5 also works.",
    save: "Save settings", saved: "Saved", moved: "Saved. The administration page is now at {url}",
    changePassword: "Change password", current: "Current password", change: "Change password",
    err_bad_port: "Ports must be between 1 and 65535.", err_same_port: "The two ports must be different.", err_bad_address: "Enter an IP address, such as 127.0.0.1.", err_bad_base_path: "Base paths may contain letters, digits and - _ . ~ between slashes.",
    err_bad_proxy: "Trusted proxies must be IP addresses or networks, such as 10.0.0.0/8.", err_bad_language: "Unknown language.", err_bad_range: "A value is out of range.", err_too_long: "A text is too long. Names can have up to 100 characters.", err_too_many: "The wheel holds up to 2000 names.",
    err_no_names: "There are no names left on the wheel.", err_spinning: "Wait until the wheel stops.", err_no_key: "Connect a healthy key first.", err_no_trng: "No healthy key is connected, and draws with the computer's generator are turned off.", err_nist_running: "A test is already running.",
    err_port_unavailable: "That port or address cannot be opened. It may be in use. Nothing was changed.", err_too_many_attempts: "Too many attempts. Wait 5 minutes.", err_bad_password: "Wrong password.", err_weak_password: "Use between 10 and 200 characters.",
    err_bad_setup_code: "Wrong setup code.", err_signed_out: "Your session has ended. Sign in again.", err_bad_request: "The request was not valid.", err_internal: "Something went wrong. Details are in the log.", err_network: "The wheel did not answer. Check that it is running.",
  },
  fr: {
    wheel: "Roue de la fortune", language: "Langue", noNames: "Aucun nom sur la roue pour l’instant",
    ready: "{n} noms sur la roue", readyOne: "1 nom sur la roue", spinning: "Tirage en cours…", winner: "Gagnant",
    winners: "Gagnants", noWinners: "Les gagnants apparaîtront ici.", round: "Tour {n}",
    offline: "Connexion perdue. Nouvelle tentative…",
    source_trng: "Hasard matériel", source_fallback: "Non tiré par le TRNG : générateur de l’ordinateur", source_simulated: "Simulé : essai seulement",
    next_trng: "Les tirages utilisent un générateur aléatoire matériel : {key}.",
    next_fallback: "Le générateur matériel est indisponible. Le prochain tirage utiliserait celui de l’ordinateur.",
    next_none: "Le générateur matériel est indisponible. Les tirages sont suspendus jusqu’à son retour.",
    next_simulated: "Mode d’essai : le générateur aléatoire est simulé.",
    nist: "Évaluation d’entropie NIST SP 800-90B",
    v_passed: "Réussie", v_failed: "Non réussie", v_untested: "Pas encore testé", v_simulated: "Générateur simulé, non valable",
    v_inactive: "Générateur non connecté", v_outdated: "Nouveau test nécessaire",
    measured: "Min-entropie mesurée", required: "Requise", perBit: "{n} bit par bit brut", perBitOut: "{n} bit par bit de sortie", samples: "Bits bruts testés", samplesOut: "Bits de sortie testés", tested: "Date",
    nistNote: "Autoévaluation avec les dix estimateurs de la section 6.3 de SP 800-90B, sur des bits bruts prélevés avant tout traitement. « Réussie » signifie que l’estimation la plus basse atteint le niveau requis et que les tests de santé du générateur réussissent. Les tests de redémarrage ne sont pas inclus. Ce n’est pas une certification du NIST.",
    nistNoteOut: "Autoévaluation avec les dix estimateurs de la section 6.3 de SP 800-90B. Cette clé traite ses bits avant de les envoyer : le test porte sur sa sortie, pas sur son bruit brut, et le résultat ne peut pas prouver la qualité de la source de bruit. « Réussie » signifie que l’estimation la plus basse atteint le niveau requis et que les tests de santé du générateur réussissent. Les tests de redémarrage ne sont pas inclus. Ce n’est pas une certification du NIST.",

    admin: "Administration", setupTitle: "Créer le mot de passe administrateur", setupHelp: "Entrez le code d’installation. Il s’affiche au démarrage de la roue et se trouve dans setup-code.txt, dans le dossier de données.",
    setupCode: "Code d’installation", password: "Mot de passe", newPassword: "Nouveau mot de passe", passwordHelp: "Au moins 10 caractères.", create: "Créer le mot de passe",
    signIn: "Se connecter", signOut: "Se déconnecter",
    draw: "Tirage", spin: "Lancer la roue", spinHelp: "Toutes les pages publiques ouvertes tournent en même temps.", saveFirst: "Enregistrez la liste avant de lancer la roue.",
    autoRemove: "Retirer le gagnant au tour suivant", autoRemoveHelp: "Le nom reste visible jusqu’au prochain lancer.", pending: "{name} quittera la roue au prochain lancer.",
    names: "Noms", namesHelp: "Un nom par ligne. Un nom écrit deux fois a deux chances.", saveNames: "Enregistrer la liste", import: "Importer un fichier", undo: "Annuler les changements", count: "{n} noms", countOne: "1 nom", unsaved: "Non enregistré",
    export: "Exporter (CSV)", clear: "Effacer les gagnants", clearSure: "Effacer tous les gagnants et recommencer au tour 1 ?", cancel: "Annuler",
    generator: "Générateur aléatoire", key_missing: "Non connecté", key_warming: "Vérification de la clé…", key_healthy: "En bonne santé", key_unhealthy: "Échec du test de santé",
    serial: "Numéro de série", entropy: "Entropie mesurée", expected: "attendu {n}", failures: "Échecs de santé depuis le démarrage",
    runNist: "Lancer le test", nistRunning_collect: "Collecte des bits : {n} %", nistRunning_analyse: "Analyse : {n} sur {total}", nistFailed: "Le dernier test s’est arrêté : {error}",
    showNist: "Afficher le résultat sur la page publique", threshold: "Min-entropie requise par bit", thresholdHelp: "Un circuit Infinite Noise parfait obtient environ 0,38 avec l’estimateur le plus sévère du NIST. Une sortie TrueRNG idéale obtient environ 0,85. Par défaut : 0,3.",
    withoutKey: "Sans clé en bonne santé", requireKey: "Ne jamais tirer avec le générateur de l’ordinateur", requireKeyHelp: "La roue ne peut pas être lancée tant qu’une clé en bonne santé n’est pas branchée.", hideFallback: "Ne pas montrer au public que le générateur de l’ordinateur a servi", hideFallbackHelp: "Ces gagnants n’ont aucune mention sur la page publique. Cette page et l’export indiquent toujours la vraie source.", hidden: "La page publique ne le dit pas.",
    keyType: "Type de clé", keyAuto: "Automatique", key: "Clé",
    estimators: "Résultat de chaque estimateur", estimator: "Estimateur", result: "Résultat",
    e_mcv: "Valeur la plus fréquente", e_collision: "Collision", e_markov: "Markov", e_compression: "Compression", e_tuple: "t-uplet", e_lrs: "Plus longue sous-chaîne répétée", e_multimcw: "Plus fréquent par fenêtre", e_lag: "Décalage", e_multimmc: "Modèle de Markov avec comptage", e_lz78y: "LZ78Y",
    settings: "Réglages", display: "Affichage", title: "Titre", defaultLanguage: "Langue par défaut", auto: "Navigateur du visiteur", seconds: "Durée du lancer (secondes)",
    network: "Réseau", publicPort: "Port public", adminPort: "Port d’administration", publicAddr: "Adresse d’écoute publique", adminAddr: "Adresse d’écoute d’administration", addrHelp: "127.0.0.1 si le proxy est sur cet ordinateur, 0.0.0.0 pour tout ordinateur.",
    publicBase: "Chemin de base public", adminBase: "Chemin de base d’administration", baseHelp: "Seulement si le proxy sert la page sous un chemin, comme /roue.",
    proxies: "Proxys de confiance", proxiesHelp: "Une adresse ou un réseau par ligne. Les en-têtes X-Forwarded de toute autre source sont ignorés.", keySerial: "Numéro de série de la clé", keySerialHelp: "Laissez vide pour trouver la clé automatiquement. Pour un TrueRNG, un port COM comme COM5 convient aussi.",
    save: "Enregistrer les réglages", saved: "Enregistré", moved: "Enregistré. La page d’administration est maintenant à {url}",
    changePassword: "Changer le mot de passe", current: "Mot de passe actuel", change: "Changer le mot de passe",
    err_bad_port: "Les ports doivent être compris entre 1 et 65535.", err_same_port: "Les deux ports doivent être différents.", err_bad_address: "Entrez une adresse IP, comme 127.0.0.1.", err_bad_base_path: "Les chemins de base acceptent des lettres, des chiffres et - _ . ~ entre des barres obliques.",
    err_bad_proxy: "Les proxys de confiance doivent être des adresses IP ou des réseaux, comme 10.0.0.0/8.", err_bad_language: "Langue inconnue.", err_bad_range: "Une valeur est hors limites.", err_too_long: "Un texte est trop long. Un nom peut avoir jusqu’à 100 caractères.", err_too_many: "La roue accepte jusqu’à 2000 noms.",
    err_no_names: "Il ne reste aucun nom sur la roue.", err_spinning: "Attendez que la roue s’arrête.", err_no_key: "Connectez d’abord une clé en bonne santé.", err_no_trng: "Aucune clé en bonne santé n’est branchée, et les tirages avec le générateur de l’ordinateur sont désactivés.", err_nist_running: "Un test est déjà en cours.",
    err_port_unavailable: "Impossible d’ouvrir ce port ou cette adresse, peut-être déjà utilisés. Rien n’a été changé.", err_too_many_attempts: "Trop d’essais. Attendez 5 minutes.", err_bad_password: "Mot de passe incorrect.", err_weak_password: "Utilisez entre 10 et 200 caractères.",
    err_bad_setup_code: "Code d’installation incorrect.", err_signed_out: "Votre session est terminée. Reconnectez-vous.", err_bad_request: "La requête n’est pas valable.", err_internal: "Une erreur s’est produite. Les détails sont dans le journal.", err_network: "La roue ne répond pas. Vérifiez qu’elle fonctionne.",
  },
  es: {
    wheel: "Ruleta de la fortuna", language: "Idioma", noNames: "Todavía no hay nombres en la ruleta",
    ready: "{n} nombres en la ruleta", readyOne: "1 nombre en la ruleta", spinning: "Sorteando…", winner: "Ganador",
    winners: "Ganadores", noWinners: "Los ganadores aparecerán aquí.", round: "Ronda {n}",
    offline: "Conexión perdida. Reintentando…",
    source_trng: "Azar por hardware", source_fallback: "No sorteado por el TRNG: generador del ordenador", source_simulated: "Simulado: solo prueba",
    next_trng: "Los sorteos usan un generador aleatorio por hardware: {key}.",
    next_fallback: "El generador por hardware no está disponible. El próximo sorteo usaría el del ordenador.",
    next_none: "El generador por hardware no está disponible. Los sorteos quedan en pausa hasta que vuelva.",
    next_simulated: "Modo de prueba: el generador aleatorio es simulado.",
    nist: "Evaluación de entropía NIST SP 800-90B",
    v_passed: "Superada", v_failed: "No superada", v_untested: "Aún sin probar", v_simulated: "Generador simulado, no válido",
    v_inactive: "Generador no conectado", v_outdated: "Se necesita otra prueba",
    measured: "Min-entropía medida", required: "Requerida", perBit: "{n} bits por bit sin procesar", perBitOut: "{n} bits por bit de salida", samples: "Bits sin procesar probados", samplesOut: "Bits de salida probados", tested: "Fecha",
    nistNote: "Autoevaluación con los diez estimadores de la sección 6.3 de SP 800-90B, sobre bits tomados antes de cualquier procesamiento. «Superada» significa que la estimación más baja alcanza el nivel requerido y que el generador supera sus pruebas de salud. No incluye las pruebas de reinicio. No es una certificación del NIST.",
    nistNoteOut: "Autoevaluación con los diez estimadores de la sección 6.3 de SP 800-90B. Esta llave procesa sus bits antes de enviarlos, así que la prueba cubre su salida y no su ruido original: el resultado no puede demostrar la calidad de la fuente de ruido. «Superada» significa que la estimación más baja alcanza el nivel requerido y que el generador supera sus pruebas de salud. No incluye las pruebas de reinicio. No es una certificación del NIST.",

    admin: "Administración", setupTitle: "Crear la contraseña de administrador", setupHelp: "Escribe el código de instalación. Aparece al iniciar la ruleta y está en setup-code.txt, en la carpeta de datos.",
    setupCode: "Código de instalación", password: "Contraseña", newPassword: "Contraseña nueva", passwordHelp: "Al menos 10 caracteres.", create: "Crear contraseña",
    signIn: "Iniciar sesión", signOut: "Cerrar sesión",
    draw: "Sorteo", spin: "Girar la ruleta", spinHelp: "Todas las páginas públicas abiertas giran a la vez.", saveFirst: "Guarda la lista antes de girar.",
    autoRemove: "Quitar al ganador en la ronda siguiente", autoRemoveHelp: "El nombre sigue visible hasta el próximo giro.", pending: "{name} saldrá de la ruleta en el próximo giro.",
    names: "Nombres", namesHelp: "Un nombre por línea. Un nombre escrito dos veces tiene dos oportunidades.", saveNames: "Guardar lista", import: "Importar un archivo", undo: "Descartar cambios", count: "{n} nombres", countOne: "1 nombre", unsaved: "Sin guardar",
    export: "Exportar (CSV)", clear: "Borrar ganadores", clearSure: "¿Borrar todos los ganadores y volver a la ronda 1?", cancel: "Cancelar",
    generator: "Generador aleatorio", key_missing: "No conectado", key_warming: "Comprobando la llave…", key_healthy: "En buen estado", key_unhealthy: "Falló la prueba de salud",
    serial: "Número de serie", entropy: "Entropía medida", expected: "esperado {n}", failures: "Fallos de salud desde el inicio",
    runNist: "Ejecutar la prueba", nistRunning_collect: "Recogiendo bits: {n} %", nistRunning_analyse: "Analizando: {n} de {total}", nistFailed: "La última prueba se detuvo: {error}",
    showNist: "Mostrar el resultado en la página pública", threshold: "Min-entropía requerida por bit", thresholdHelp: "Un circuito Infinite Noise perfecto obtiene unos 0,38 con el estimador más estricto del NIST. Una salida TrueRNG ideal obtiene unos 0,85. Valor inicial: 0,3.",
    withoutKey: "Sin una llave en buen estado", requireKey: "No sortear nunca con el generador del ordenador", requireKeyHelp: "La ruleta no puede girar hasta que haya una llave en buen estado.", hideFallback: "No mostrar al público que se usó el generador del ordenador", hideFallbackHelp: "Esos ganadores no llevan ninguna indicación en la página pública. Esta página y la exportación siguen mostrando el origen real.", hidden: "La página pública no lo indica.",
    keyType: "Tipo de llave", keyAuto: "Automático", key: "Llave",
    estimators: "Resultado de cada estimador", estimator: "Estimador", result: "Resultado",
    e_mcv: "Valor más común", e_collision: "Colisión", e_markov: "Markov", e_compression: "Compresión", e_tuple: "t-tupla", e_lrs: "Subcadena repetida más larga", e_multimcw: "Más común por ventana", e_lag: "Retardo", e_multimmc: "Modelo de Markov con recuento", e_lz78y: "LZ78Y",
    settings: "Ajustes", display: "Pantalla", title: "Título", defaultLanguage: "Idioma inicial", auto: "Navegador del visitante", seconds: "Duración del giro (segundos)",
    network: "Red", publicPort: "Puerto público", adminPort: "Puerto de administración", publicAddr: "Dirección de escucha pública", adminAddr: "Dirección de escucha de administración", addrHelp: "127.0.0.1 si el proxy está en este ordenador, 0.0.0.0 para cualquier ordenador.",
    publicBase: "Ruta base pública", adminBase: "Ruta base de administración", baseHelp: "Solo si el proxy sirve la página bajo una ruta, como /ruleta.",
    proxies: "Proxies de confianza", proxiesHelp: "Una dirección o red por línea. Se ignoran las cabeceras X-Forwarded de cualquier otro origen.", keySerial: "Número de serie de la llave", keySerialHelp: "Déjalo vacío para encontrar la llave automáticamente. Para un TrueRNG también sirve un puerto COM, como COM5.",
    save: "Guardar ajustes", saved: "Guardado", moved: "Guardado. La página de administración está ahora en {url}",
    changePassword: "Cambiar contraseña", current: "Contraseña actual", change: "Cambiar contraseña",
    err_bad_port: "Los puertos deben estar entre 1 y 65535.", err_same_port: "Los dos puertos deben ser distintos.", err_bad_address: "Escribe una dirección IP, como 127.0.0.1.", err_bad_base_path: "Las rutas base admiten letras, números y - _ . ~ entre barras.",
    err_bad_proxy: "Los proxies de confianza deben ser direcciones IP o redes, como 10.0.0.0/8.", err_bad_language: "Idioma desconocido.", err_bad_range: "Un valor está fuera de los límites.", err_too_long: "Un texto es demasiado largo. Un nombre puede tener hasta 100 caracteres.", err_too_many: "La ruleta admite hasta 2000 nombres.",
    err_no_names: "No quedan nombres en la ruleta.", err_spinning: "Espera a que la ruleta se detenga.", err_no_key: "Conecta primero una llave en buen estado.", err_no_trng: "No hay ninguna llave en buen estado y los sorteos con el generador del ordenador están desactivados.", err_nist_running: "Ya hay una prueba en curso.",
    err_port_unavailable: "No se puede abrir ese puerto o dirección; quizá esté en uso. No se cambió nada.", err_too_many_attempts: "Demasiados intentos. Espera 5 minutos.", err_bad_password: "Contraseña incorrecta.", err_weak_password: "Usa entre 10 y 200 caracteres.",
    err_bad_setup_code: "Código de instalación incorrecto.", err_signed_out: "Tu sesión ha terminado. Inicia sesión otra vez.", err_bad_request: "La solicitud no es válida.", err_internal: "Algo salió mal. Los detalles están en el registro.", err_network: "La ruleta no responde. Comprueba que esté en marcha.",
  },
};

const storageKey = "wheel-language";
let chosen = null;
try {
  chosen = localStorage.getItem(storageKey);
} catch { /* storage is blocked: use the default */ }
const fromLink = new URLSearchParams(location.search).get("lang");
if (texts[fromLink]) chosen = fromLink;

export let lang = "en";
let onChange = () => {};
let shown = null; // the language the page is written in

function resolve(fallback) {
  if (texts[chosen]) return chosen;
  if (texts[fallback]) return fallback;
  for (const l of navigator.languages || []) {
    const short = l.slice(0, 2).toLowerCase();
    if (texts[short]) return short;
  }
  return "en";
}

export function t(key, values = {}) {
  const text = texts[lang][key] ?? texts.en[key] ?? key;
  return text.replace(/\{(\w+)\}/g, (_, name) => values[name] ?? "");
}

export const number = (n, digits = 0) => n.toLocaleString(lang, { minimumFractionDigits: digits, maximumFractionDigits: digits });
export const dateTime = (iso) => new Date(iso).toLocaleString(lang, { dateStyle: "medium", timeStyle: "short" });
export const plural = (key, n) => (n === 1 ? t(key + "One") : t(key, { n: number(n) }));

// setDefault applies the administrator's default, unless the visitor chose.
export function setDefault(fallback) {
  const next = resolve(fallback);
  if (next === shown) return;
  lang = shown = next;
  document.documentElement.lang = lang;
  for (const node of document.querySelectorAll("[data-t]")) node.textContent = t(node.dataset.t);
  for (const node of document.querySelectorAll("[data-t-label]")) node.setAttribute("aria-label", t(node.dataset.tLabel));
  for (const node of document.querySelectorAll("select.language")) node.value = lang;
  onChange();
}

export function start(changed) {
  onChange = changed;
  for (const select of document.querySelectorAll("select.language")) {
    select.addEventListener("change", () => {
      chosen = select.value;
      try {
        localStorage.setItem(storageKey, chosen);
      } catch { /* the choice lasts until the page closes */ }
      setDefault("auto");
    });
  }
}

// el builds an element. Text is always inserted as text, never as HTML.
export function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export const keyName = (kind) => ({ infnoise: "Infinite Noise", truerng: "TrueRNG" })[kind] ?? "";

// setText also changes what a later change of language shows.
export function setText(node, key) {
  node.dataset.t = key;
  node.textContent = t(key);
}

// nistTexts picks the wording: a TrueRNG is tested on its output, not on raw bits.
export function nistTexts(nist, currentKey) {
  const out = (nist.result?.kind || currentKey) === "truerng";
  return out ? { note: "nistNoteOut", perBit: "perBitOut", samples: "samplesOut" } : { note: "nistNote", perBit: "perBit", samples: "samples" };
}

// winnerItem is one line of the winners list on both pages.
export function winnerItem(w) {
  const item = el("li", "winner " + w.source);
  item.append(el("span", "round", t("round", { n: w.round })), el("strong", "name", w.name), el("time", "", dateTime(w.time)));
  if (w.source) item.append(el("span", "source", t("source_" + w.source)));
  return item;
}
