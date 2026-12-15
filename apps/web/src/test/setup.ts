import { vi } from 'vitest';
import '@testing-library/jest-dom';

// Node 25+ expõe Web Storage nativo (localStorage, sessionStorage, Storage) no global. O Vitest não sobrescreve
// globais que já existem, então o jsdom fica encoberto (localStorage do Node é undefined sem --localstorage-file).
// Repõe os três do jsdom juntos, para vi.spyOn(Storage.prototype, ...) valer para as instâncias. Issue #188.
const jsdomWindow = (globalThis as { jsdom?: { window: Record<string, unknown> } }).jsdom?.window;
if (jsdomWindow) {
  for (const key of ['localStorage', 'sessionStorage', 'Storage'] as const) {
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value: jsdomWindow[key] });
  }
}

// Mock global de WebRTC e APIs do navegador para testes no ambiente jsdom
if (typeof window !== 'undefined') {
  // @ts-ignore
  window.HTMLMediaElement.prototype.play = vi.fn().mockResolvedValue(undefined);
  // @ts-ignore
  window.HTMLMediaElement.prototype.pause = vi.fn();

  // @ts-ignore
  globalThis.MediaStream = class MockMediaStream {
    getTracks() { return []; }
    getVideoTracks() { return []; }
    getAudioTracks() { return []; }
    addEventListener = vi.fn();
    removeEventListener = vi.fn();
  };
}
