import React, { useState } from 'react';
import { Alert, Button, TextInput } from '@mlab/ui';
import { opsApi, OpsApiError, type Session } from './api';

/**
 * Entrada em dois passos (RF-5806, RF-5807): nome e senha, depois o PIN de 4 dígitos. Serve para entrar e para
 * renovar a sessão (RF-5834). Todo erro mostra a mensagem genérica do servidor.
 */
export const Credentials: React.FC<{ onSession: (s: Session) => void; submitLabel?: string; compact?: boolean }> = ({
  onSession,
  submitLabel = 'Continuar',
  compact = false,
}) => {
  const [step, setStep] = useState<'login' | 'pin'>('login');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [pin, setPin] = useState('');
  const [preToken, setPreToken] = useState('');
  const [pinFails, setPinFails] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const fail = (err: unknown) => {
    setError(err instanceof OpsApiError ? err.message : 'Não foi possível conectar.');
  };

  const submitLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await opsApi.login(name, password);
      setPreToken(res.pre_token);
      setPinFails(0);
      setPassword('');
      setStep('pin');
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const submitPin = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await opsApi.pin(preToken, pin);
      setPin('');
      onSession({ token: res.token, expiresAt: res.expires_at });
    } catch (err) {
      setPin('');
      // O 3º PIN errado invalida o primeiro passo (RF-5807); bloqueio por IP (429) também volta ao começo.
      const fails = pinFails + 1;
      setPinFails(fails);
      if (fails >= 3 || (err instanceof OpsApiError && err.status !== 401)) setStep('login');
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const gap = compact ? 10 : 14;

  return step === 'login' ? (
    <form onSubmit={submitLogin} style={{ display: 'grid', gap }} aria-label="Etapa de nome e senha">
      {error && <Alert variant="error" message={error} />}
      <TextInput label="Nome" value={name} onChange={(e) => setName(e.target.value)} autoComplete="username" autoFocus required />
      <TextInput
        label="Senha"
        type="password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        autoComplete="current-password"
        required
      />
      <Button type="submit" loading={busy} disabled={!name || !password} fullWidth>
        {submitLabel}
      </Button>
    </form>
  ) : (
    <form onSubmit={submitPin} style={{ display: 'grid', gap }} aria-label="Etapa do código">
      {error && <Alert variant="error" message={error} />}
      <TextInput
        label="PIN"
        value={pin}
        onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 4))}
        inputMode="numeric"
        autoComplete="one-time-code"
        type="password"
        maxLength={4}
        helperText="4 dígitos"
        autoFocus
        required
      />
      <Button type="submit" loading={busy} disabled={pin.length !== 4} fullWidth>
        Entrar
      </Button>
      <Button
        type="button"
        variant="ghost"
        onClick={() => {
          setStep('login');
          setError(null);
          setPin('');
        }}
      >
        Voltar
      </Button>
    </form>
  );
};
