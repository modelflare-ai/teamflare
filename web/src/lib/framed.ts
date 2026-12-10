/**
 * Inside modelflare.dev the console is shown in a frame on Modelflare's page
 * at /org, under Modelflare's own header; a console anywhere else refuses to
 * be framed. There Modelflare's theme and language apply (lib/host.ts).
 */
export const framed = window.self !== window.top
