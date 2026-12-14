import { renderHook, waitFor, act } from '@testing-library/react';
import { describe, it, expect, vi, afterEach } from 'vitest';
import type { UpdateState } from '@mlab/types';
import { useUpdateState } from './useUpdateState';

const off: UpdateState = { mode: 'off', status: 'idle', autoCheck: true, roomActive: false };
const auto: UpdateState = { mode: 'auto', status: 'idle', autoCheck: true, roomActive: false };

describe('useUpdateState', () => {
  afterEach(() => {
    const api = window.electronAPI;
    vi.mocked(api.getUpdateState).mockReset().mockResolvedValue(off);
    vi.mocked(api.onUpdateState).mockReset().mockImplementation(() => () => {});
    vi.mocked(api.setUpdateAutoCheck).mockReset().mockResolvedValue(off);
    vi.mocked(api.checkForUpdatesNow).mockReset().mockResolvedValue('failed');
    vi.mocked(api.installUpdateNow).mockReset().mockResolvedValue(false);
    vi.mocked(api.openUpdateDownload).mockReset().mockResolvedValue(false);
  });

  it('lê o estado inicial do main', async () => {
    vi.mocked(window.electronAPI.getUpdateState).mockResolvedValueOnce(auto);
    const { result } = renderHook(() => useUpdateState());
    await waitFor(() => expect(result.current.state).toEqual(auto));
  });

  it('segue o evento update:state e cancela a inscrição ao desmontar', async () => {
    let push: ((s: UpdateState) => void) | undefined;
    const unsubscribe = vi.fn();
    vi.mocked(window.electronAPI.onUpdateState).mockImplementationOnce((cb) => {
      push = cb;
      return unsubscribe;
    });
    const { result, unmount } = renderHook(() => useUpdateState());
    await waitFor(() => expect(result.current.state).toEqual(off));
    act(() => push?.({ ...auto, status: 'downloading', version: '2.7.0', percent: 40 }));
    expect(result.current.state).toMatchObject({ status: 'downloading', percent: 40 });
    unmount();
    expect(unsubscribe).toHaveBeenCalled();
  });

  it('um evento que chega antes do estado inicial prevalece', async () => {
    const ready: UpdateState = { ...auto, status: 'ready', version: '2.7.0' };
    vi.mocked(window.electronAPI.onUpdateState).mockImplementationOnce((cb) => {
      cb(ready);
      return () => {};
    });
    const { result } = renderHook(() => useUpdateState());
    await waitFor(() => expect(window.electronAPI.getUpdateState).toHaveBeenCalled());
    await Promise.resolve();
    expect(result.current.state).toEqual(ready);
  });

  it('fica em null quando o IPC falha', async () => {
    vi.mocked(window.electronAPI.getUpdateState).mockRejectedValueOnce(new Error('sem canal'));
    const { result } = renderHook(() => useUpdateState());
    await waitFor(() => expect(window.electronAPI.getUpdateState).toHaveBeenCalled());
    await Promise.resolve();
    expect(result.current.state).toBeNull();
  });

  it('repassa as ações ao main e aplica o estado devolvido pela preferência', async () => {
    vi.mocked(window.electronAPI.setUpdateAutoCheck).mockResolvedValueOnce({ ...auto, autoCheck: false });
    const { result } = renderHook(() => useUpdateState());
    act(() => {
      result.current.checkNow();
      result.current.installNow();
      result.current.openDownload();
      result.current.setAutoCheck(false);
    });
    await waitFor(() => expect(result.current.state?.autoCheck).toBe(false));
    expect(window.electronAPI.checkForUpdatesNow).toHaveBeenCalled();
    expect(window.electronAPI.installUpdateNow).toHaveBeenCalled();
    expect(window.electronAPI.openUpdateDownload).toHaveBeenCalled();
    expect(window.electronAPI.setUpdateAutoCheck).toHaveBeenCalledWith(false);
  });
});
