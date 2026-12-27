for (const signal of ["SIGTERM", "SIGINT"]) process.on(signal, () => process.exit(0));
require("./dist/index.js");
