/**
 * Specs do E2E do aluno (004/T406). O ID do item da matriz de smoke abre o título de cada teste.
 * Testes marcados com @mobile rodam também no projeto mobile (Pixel 7).
 */
import { test, expect, joinAsStudent, expectVideoPlaying } from './fixtures';
import { API_URL } from './constants';

const MATRICULA = '2025116TADS0001';

test('A9 @mobile entrada pela raiz, validação da matrícula e acesso ao vivo', async ({ page, prof }) => {
  await page.goto('/');
  await expect(page).toHaveURL(new RegExp(`/${prof.slug}/entrar$`));

  await page.getByLabel('Nome Completo').fill('Aluna Teste');
  await page.getByLabel('Matrícula').fill('ABC');
  await page.getByRole('button', { name: /Entrar na aula/ }).click();
  await expect(page.getByRole('alert')).toBeVisible();
  await expect(page).toHaveURL(/\/entrar$/);

  await page.getByLabel('Matrícula').fill(MATRICULA);
  await page.getByRole('button', { name: /Entrar na aula/ }).click();
  await expect(page).toHaveURL(new RegExp(`/${prof.slug}/ao-vivo$`));
});

test('A10 @mobile vídeo chega ao aluno, autoplay e controles de tela', async ({ page, prof }, testInfo) => {
  await joinAsStudent(page, prof.slug, 'Aluno Video', MATRICULA);
  await expectVideoPlaying(page);

  const video = page.locator('video').first();
  const banner = page.getByRole('button', { name: /Clique para Ativar Som/ });
  if (await banner.isVisible()) {
    await banner.click();
    await expect(banner).toBeHidden();
  }
  await expect.poll(() => video.evaluate((v: HTMLVideoElement) => v.muted)).toBe(false);

  if (testInfo.project.name === 'desktop') {
    await expect(page.getByRole('button', { name: 'Tela Cheia' }).first()).toBeVisible();
    await expect(page.getByRole('button', { name: 'Picture-in-Picture' }).first()).toBeVisible();
  }
});

test('A13 @mobile aluno lista e baixa o arquivo enviado pelo professor', async ({ page, prof }) => {
  await joinAsStudent(page, prof.slug, 'Aluno Arquivos', MATRICULA);
  const file = await prof.upload('material-aula.txt', 'conteudo do material');

  // 050/RF-5004: o nome do botão traz a contagem; esperar por ela confirma que o aviso do arquivo chegou ao aluno e
  // não depende da ordem entre o clique e esse aviso (#149).
  await page.getByRole('button', { name: /Arquivos da aula \(1 arquivo\)/i }).first().click();
  const link = page.locator(`a[download="${file.name}"]`).first();
  await expect(link).toBeVisible();
  expect(await link.getAttribute('href')).toContain('token=');

  const [download] = await Promise.all([page.waitForEvent('download'), link.click()]);
  expect(download.suggestedFilename()).toBe('material-aula.txt');
  const stream = await download.createReadStream();
  const chunks: Buffer[] = [];
  for await (const c of stream) chunks.push(c as Buffer);
  expect(Buffer.concat(chunks).toString()).toBe('conteudo do material');
});

test('A14 chat público, privado e mensagem fixada pelo professor', async ({ page, prof }) => {
  await joinAsStudent(page, prof.slug, 'Aluno Chat', MATRICULA);

  await page.getByPlaceholder('Mensagem para toda a turma...').fill('ola turma e2e');
  await page.getByPlaceholder('Mensagem para toda a turma...').press('Enter');
  await expect(page.getByText('ola turma e2e')).toBeVisible();
  await prof.waitFor('chat-message', (p) => p.content?.includes('ola turma e2e'));

  await prof.send('chat-message', { content: 'aviso do professor e2e' });
  await expect(page.getByText('aviso do professor e2e').first()).toBeVisible();
  const echo = await prof.waitFor('chat-message', (p) => p.content?.includes('aviso do professor e2e'));
  await prof.send('pin-message', { message_id: echo.payload.message_id, pinned: true });
  await expect(page.getByTestId('pinned-public-section')).toContainText('aviso do professor e2e');

  await page.getByRole('button', { name: /Privado com Professor/ }).click();
  await page.getByPlaceholder('Dúvida privada ao professor...').fill('duvida privada e2e');
  await page.getByPlaceholder('Dúvida privada ao professor...').press('Enter');
  await prof.waitFor('chat-message', (p) => p.is_private && p.content?.includes('duvida privada e2e'));
});

test('A15 @mobile levantar e abaixar a mão', async ({ page, prof }) => {
  await joinAsStudent(page, prof.slug, 'Aluno Mao', MATRICULA);
  // A barra de controles fica sob o <video> para o Playwright (o vídeo intercepta o clique); o clique é
  // disparado direto no botão para testar o fluxo da mão, não o empilhamento visual (confirmado no celular).
  await page.getByRole('button', { name: 'Levantar mão' }).first().dispatchEvent('click');
  await expect(page.getByRole('button', { name: 'Abaixar mão' }).first()).toBeAttached();
  await prof.waitFor('hand-updated', (p) => p.raised === true);

  // 006/RF-601: o aviso não fica limitado a metade da área do vídeo (antes, no celular, ficava comprimido).
  const banner = page.getByTestId('hand-raised-banner');
  await expect(banner).toBeVisible();
  const bannerBox = await banner.boundingBox();
  const areaBox = await banner.locator('..').boundingBox();
  expect(bannerBox && areaBox).toBeTruthy();
  if (page.viewportSize()!.width < 768) {
    expect(bannerBox!.width).toBeGreaterThan(areaBox!.width / 2);
  }
  expect(bannerBox!.x).toBeGreaterThanOrEqual(areaBox!.x);
  expect(bannerBox!.x + bannerBox!.width).toBeLessThanOrEqual(areaBox!.x + areaBox!.width);

  await page.getByRole('button', { name: 'Abaixar mão' }).first().dispatchEvent('click');
  await expect(page.getByRole('button', { name: 'Levantar mão' }).first()).toBeAttached();
  await prof.waitFor('hand-updated', (p) => p.raised === false);
});

test('A18 aluno reconecta sozinho quando o WebSocket cai', async ({ page, prof }) => {
  const routes: { close: (o?: { code?: number; reason?: string }) => Promise<void> }[] = [];
  await page.routeWebSocket(/\/ws\/rooms\//, (ws) => {
    ws.connectToServer();
    routes.push(ws);
  });
  await joinAsStudent(page, prof.slug, 'Aluno Reconexao', MATRICULA);
  await expect.poll(() => routes.length).toBeGreaterThanOrEqual(1);
  const before = routes.length;

  await routes[routes.length - 1].close({ code: 4000, reason: 'queda simulada' });
  await expect.poll(() => routes.length, { timeout: 20_000 }).toBeGreaterThan(before);
  await expect(page).toHaveURL(/\/ao-vivo$/);
  await expectVideoPlaying(page);
});

test('A22 queda só do WebSocket do aluno não recria a mídia (059/RF-5906)', async ({ page, prof }) => {
  const routes: { close: (o?: { code?: number; reason?: string }) => Promise<void>; sent: string[] }[] = [];
  await page.routeWebSocket(/\/ws\/rooms\//, (ws) => {
    const server = ws.connectToServer();
    const sent: string[] = [];
    ws.onMessage((message) => {
      sent.push(String(message));
      server.send(message);
    });
    routes.push({ close: (o) => ws.close(o), sent });
  });
  await joinAsStudent(page, prof.slug, 'Aluno Midia Mantida', MATRICULA);
  await expectVideoPlaying(page);

  const video = page.locator('video').first();
  const trackId = () => video.evaluate((v: HTMLVideoElement) => (v.srcObject as MediaStream | null)?.getVideoTracks()[0]?.id ?? '');
  const before = await trackId();
  const count = routes.length;

  await routes[count - 1].close({ code: 4000, reason: 'queda simulada' });
  await expect.poll(() => routes.length, { timeout: 20_000 }).toBeGreaterThan(count);
  // Dá tempo para uma eventual nova assinatura sair pela sinalização nova.
  await page.waitForTimeout(3_000);

  const types = routes[routes.length - 1].sent.map((m) => {
    try {
      return JSON.parse(m).type as string;
    } catch {
      return '';
    }
  });
  expect(types).not.toContain('subscribe-request');
  expect(await trackId()).toBe(before);
  await expectVideoPlaying(page);
});

test('A23 aluno entra em h, sobe para f e o vídeo segue sem travar na troca (059/RF-5911, RF-5912)', async ({ page, prof }) => {
  await joinAsStudent(page, prof.slug, 'Aluno Camadas', MATRICULA);
  await expectVideoPlaying(page);
  const video = page.locator('video').first();
  const width = () => video.evaluate((v: HTMLVideoElement) => v.videoWidth);
  // O publisher do E2E envia 320, 640 e 960 px de largura (q, h, f); o aluno entra em h.
  expect(await width()).toBe(640);

  // Com a rede boa, a SFU sobe o aluno para f depois de alguns segundos.
  await expect.poll(width, { timeout: 30_000 }).toBe(960);

  // Depois da troca, o vídeo continua avançando e decodificando quadros novos.
  await expectVideoPlaying(page);
  const decoded = () => video.evaluate((v: HTMLVideoElement) => v.getVideoPlaybackQuality().totalVideoFrames);
  const before = await decoded();
  await expect.poll(decoded, { timeout: 10_000 }).toBeGreaterThan(before + 30);
});

test('A3 professor encerra a sala e o aluno volta para a entrada com aviso', async ({ page, prof }, testInfo) => {
  // Registra os frames do WebSocket do aluno como evidência (tipo da mensagem e fechamento).
  const frames: string[] = [];
  page.on('websocket', (ws) => {
    frames.push(`open ${new URL(ws.url()).pathname}`);
    ws.on('framereceived', (f) => {
      try {
        frames.push(`recv ${JSON.parse(String(f.payload)).type}`);
      } catch {
        frames.push('recv (não-JSON)');
      }
    });
    ws.on('close', () => frames.push('close'));
  });
  await joinAsStudent(page, prof.slug, 'Aluno Encerramento', MATRICULA);
  await expectVideoPlaying(page);
  expect(await prof.closeRoom()).toBe(200);
  await page.waitForTimeout(1_000);
  await testInfo.attach('frames-websocket-aluno', { body: frames.join('\n'), contentType: 'text/plain' });
  expect(frames, 'aluno deveria receber room-closed').toContain('recv room-closed');
  await expect(page).toHaveURL(/\/entrar$/);
  await expect(page.getByRole('alert')).toContainText(/encerrada/i);
});

test('A19 mesma matrícula em outra aba é recusada e a sessão anterior continua', async ({ page, prof, browser }) => {
  await joinAsStudent(page, prof.slug, 'Aluno Aba 1', MATRICULA);
  // 042/RF-4201: só tenta a segunda entrada depois que o hub registrou a aba 1 (o mesmo estado que o join consulta).
  await prof.waitFor('participant-joined', (p) => p.student_id === MATRICULA);

  const otherContext = await browser.newContext();
  try {
    const other = await otherContext.newPage();
    await other.goto(`/${prof.slug}/entrar`);
    await other.getByLabel('Nome Completo').fill('Aluno Aba 2');
    await other.getByLabel('Matrícula').fill(MATRICULA);
    await other.getByRole('button', { name: /Entrar na aula/ }).click();

    // RN-04 + ADR 0010 (027/RF-2701): a nova entrada recebe 409 e fica na entrada com o aviso (042/RF-4202).
    await expect(other.getByRole('alert')).toContainText('Esta matrícula já está conectada nesta transmissão.');
    await expect(other).toHaveURL(/\/entrar$/);
    // A sessão existente não muda (042/RF-4203).
    await expect(page).toHaveURL(/\/ao-vivo$/);
  } finally {
    await otherContext.close();
  }
});

test('A20 aluno recebe aviso de limite do chat sem ser desconectado', async ({ page, prof }) => {
  await joinAsStudent(page, prof.slug, 'Aluno Rate', MATRICULA);
  const input = page.getByPlaceholder('Mensagem para toda a turma...');
  for (let i = 1; i <= 6; i++) {
    await input.fill(`rajada ${i}`);
    await input.press('Enter');
  }
  // Plano da 001 (§10b): "O cliente exibe feedback visual ao receber CHAT_RATE_LIMITED".
  await expect(page.getByText(/limite|aguarde|muitas mensagens|devagar/i).first()).toBeVisible({ timeout: 5_000 });
  await expect(page).toHaveURL(/\/ao-vivo$/);
});

// 062-entrada-sem-matricula (ADR 0016, RF-6203, RF-6204, RF-6207).
test('A62 convidado entra só com o nome quando o professor libera a entrada sem matrícula', async ({ page, prof, request }) => {
  // Opção desligada (padrão): a página exige a matrícula e a API recusa o join sem ela, mesmo em chamada direta.
  await page.goto(`/${prof.slug}/entrar`);
  await page.getByLabel('Nome Completo').fill('Carla Convidada');
  await page.getByRole('button', { name: /Entrar na aula/ }).click();
  await expect(page).toHaveURL(/\/entrar$/);
  const direto = await request.post(`${API_URL}/rooms/${prof.roomId}/join`, { data: { name: 'Carla Convidada', student_id: '' } });
  expect(direto.status()).toBe(400);

  // O professor libera: o campo fica opcional e a convidada entra só com o nome.
  expect(await prof.setJoinPolicy(false)).toBe(200);
  await page.reload();
  await expect(page.getByLabel('Matrícula (opcional)')).toBeVisible();
  await page.getByLabel('Nome Completo').fill('Carla Convidada');
  await page.getByRole('button', { name: /Entrar na aula/ }).click();
  await expect(page).toHaveURL(new RegExp(`/${prof.slug}/ao-vivo$`));
  await expectVideoPlaying(page);

  // O chat funciona e a mensagem chega ao professor com o nome e sem matrícula.
  await page.getByPlaceholder('Mensagem para toda a turma...').fill('ola sou convidada');
  await page.getByPlaceholder('Mensagem para toda a turma...').press('Enter');
  const msg = await prof.waitFor('chat-message', (p) => p.content?.includes('ola sou convidada'));
  expect(msg.payload.name).toBe('Carla Convidada');
  expect(msg.payload.student_id ?? '').toBe('');
});
