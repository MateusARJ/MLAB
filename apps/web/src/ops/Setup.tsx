import React, { useState } from 'react';
import { Alert, Button, TextInput } from '@mlab/ui';
import { opsApi, OpsApiError } from './api';

/**
 * Cadastro da credencial do painel (RF-5804). Só abre pela janela do app do professor (token de uso único). Ao
 * concluir, mostra uma única vez o endereço do painel.
 */
export const Setup: React.FC = () => {
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [pin, setPin] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [panelUrl, setPanelUrl] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (password !== confirm) {
      setErrors({ confirm: 'As senhas não conferem.' });
      return;
    }
    setErrors({});
    setBusy(true);
    try {
      const res = await opsApi.setup(name, password, pin);
      setPassword('');
      setConfirm('');
      setPin('');
      setPanelUrl(`${window.location.origin}${res.panel_path}`);
    } catch (err) {
      if (err instanceof OpsApiError && err.field) {
        setErrors({ [err.field]: err.message });
      } else if (err instanceof OpsApiError && err.session) {
        setError('Este cadastro expirou. Feche a janela e use o atalho de novo.');
      } else {
        setError(err instanceof OpsApiError ? err.message : 'Não foi possível concluir o cadastro.');
      }
    } finally {
      setBusy(false);
    }
  };

  const copy = async () => {
    if (!panelUrl) return;
    try {
      await navigator.clipboard.writeText(panelUrl);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };

  if (panelUrl) {
    return (
      <div style={{ display: 'grid', gap: 14 }}>
        <h1 style={{ fontSize: 'var(--fs-title)' }}>Cadastro concluído</h1>
        <p style={{ color: 'var(--text-2)' }}>
          Guarde este endereço: ele não aparece em nenhum outro lugar. Abra-o em qualquer computador da rede.
        </p>
        <code
          data-testid="panel-url"
          style={{ padding: 10, borderRadius: 8, background: 'var(--surface-2)', overflowWrap: 'anywhere', fontFamily: 'var(--font-mono)' }}
        >
          {panelUrl}
        </code>
        <Button onClick={copy}>{copied ? 'Copiado' : 'Copiar endereço'}</Button>
      </div>
    );
  }

  return (
    <form onSubmit={submit} style={{ display: 'grid', gap: 14 }} aria-label="Cadastro">
      <h1 style={{ fontSize: 'var(--fs-title)' }}>Cadastro de acesso</h1>
      {error && <Alert variant="error" message={error} />}
      <TextInput label="Nome" value={name} onChange={(e) => setName(e.target.value)} error={errors.name} helperText="3 a 64 caracteres" autoFocus required />
      <TextInput
        label="Senha"
        type="password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        error={errors.password}
        helperText="10 a 128 caracteres"
        autoComplete="new-password"
        required
      />
      <TextInput
        label="Confirmar senha"
        type="password"
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
        error={errors.confirm}
        autoComplete="new-password"
        required
      />
      <TextInput
        label="PIN"
        type="password"
        inputMode="numeric"
        value={pin}
        onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 4))}
        error={errors.pin}
        helperText="4 dígitos"
        maxLength={4}
        required
      />
      <Button type="submit" loading={busy} disabled={!name || !password || !confirm || pin.length !== 4} fullWidth>
        Cadastrar
      </Button>
    </form>
  );
};
