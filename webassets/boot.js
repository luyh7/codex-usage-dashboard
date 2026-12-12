// The Go runtime supplies the renderer and the complete application.
(async () => {
  const go = new Go();
  const { instance } = await WebAssembly.instantiateStreaming(fetch("/app.wasm"), go.importObject);
  await go.run(instance);
})().catch(error => {
  (document.querySelector("[role=status]") || document.body).textContent = String(error);
});
