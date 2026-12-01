import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { useQueryClient, type QueryClient } from '@tanstack/react-query';
import { StrictMode, useEffect } from 'react';
import type { AxiosResponse } from 'axios';
import { apiClient } from '@/lib/api';
import { LoginPage } from './LoginPage';
import { renderWithQuery } from '@/test/render';
import { redirectToApiPath } from '@/lib/oauth';
import { server } from '@/test/msw/server';
import { defaultRegistrationPolicy } from '@/test/auth-policy';

function QueryClientCapture({ onCapture }: { onCapture: (queryClient: QueryClient) => void }) {
  const queryClient = useQueryClient();
  useEffect(() => onCapture(queryClient), [onCapture, queryClient]);
  return null;
}

vi.mock('@/lib/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/lib/oauth')>('@/lib/oauth');
  return {
    ...actual,
    redirectToApiPath: vi.fn(),
  };
});

describe('LoginPage', () => {
  beforeEach(() => {
    vi.mocked(redirectToApiPath).mockClear();
    window.localStorage.clear();
    server.use(http.get('/api/status', () => HttpResponse.json({ success: true, data: defaultRegistrationPolicy })));
  });

  afterEach(() => { window.localStorage.clear(); delete window.turnstile; });

  it('starts OAuth login from provider buttons', async () => {
    const user = userEvent.setup();

    renderWithQuery(
      <MemoryRouter initialEntries={['/login']}>
        <LoginPage />
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'GitHub' }));

    expect(redirectToApiPath).toHaveBeenCalledWith('/oauth/github');
  });

  it('clears the previous user identity when a new session starts', async () => {
    const user = userEvent.setup();
    const captureQueryClient = vi.fn<(queryClient: QueryClient) => void>();
    window.localStorage.setItem('token', 'old-token');
    window.localStorage.setItem('userId', '42');
    window.localStorage.setItem('userRole', '10');
    server.use(
      http.post('/api/user/login', () =>
        HttpResponse.json({ success: true, data: { token: 'new-token' } }),
      ),
    );

    renderWithQuery(
      <MemoryRouter initialEntries={['/login']}>
        <LoginPage />
        <QueryClientCapture onCapture={captureQueryClient} />
      </MemoryRouter>,
    );

    await waitFor(() => expect(captureQueryClient).toHaveBeenCalledOnce());
    const queryClient = captureQueryClient.mock.calls[0][0];
    queryClient.setQueryData(['old-session-data'], { secret: true });

    await user.type(screen.getByLabelText('用户名'), 'bob');
    await user.type(screen.getByLabelText('密码'), 'password-1');
    await user.click(screen.getByRole('button', { name: '登录' }));

    await waitFor(() => expect(window.localStorage.getItem('token')).toBe('new-token'));
    expect(window.localStorage.getItem('userId')).toBeNull();
    expect(window.localStorage.getItem('userRole')).toBeNull();
    expect(queryClient.getQueryData(['old-session-data'])).toBeUndefined();
  });

  it('switches between login and registration with accessible tabs', async () => {
    const user = userEvent.setup();

    renderWithQuery(
      <MemoryRouter initialEntries={['/login']}>
        <LoginPage />
      </MemoryRouter>,
    );

    const loginTab = screen.getByRole('tab', { name: '登录' });
    const registerTab = screen.getByRole('tab', { name: '注册' });
    expect(loginTab).toHaveAttribute('aria-selected', 'true');
    expect(screen.queryByLabelText('确认密码')).not.toBeInTheDocument();

    await user.click(registerTab);

    expect(screen.getByRole('tab', { name: '注册' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByLabelText('确认密码')).toHaveAttribute('autocomplete', 'new-password');
    expect(screen.getByRole('checkbox', { name: /我已阅读并同意/ })).not.toBeChecked();
    expect(screen.getByRole('link', { name: '《用户协议》' })).toHaveAttribute('href', '/terms');
    expect(screen.getByRole('link', { name: '《隐私政策》' })).toHaveAttribute('href', '/privacy');

    await user.keyboard('{ArrowLeft}');

    expect(screen.getByRole('tab', { name: '登录' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tab', { name: '登录' })).toHaveFocus();
  });

  it('requires explicit agreement before registration', async () => {
    const user = userEvent.setup();

    renderWithQuery(
      <MemoryRouter initialEntries={['/register']}>
        <LoginPage />
      </MemoryRouter>,
    );

    await user.type(screen.getByLabelText('用户名'), 'alice');
    await user.type(screen.getByLabelText('密码'), 'password-1');
    await user.type(screen.getByLabelText('确认密码'), 'password-1');
    await user.click(screen.getByRole('button', { name: '注册账号' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('请先阅读并同意用户协议和隐私政策');
  });

  it('translates the registration legal consent and validation in English', async () => {
    const user = userEvent.setup();
    window.localStorage.setItem('web:language', JSON.stringify('en-US'));

    renderWithQuery(
      <MemoryRouter initialEntries={['/register']}>
        <LoginPage />
      </MemoryRouter>,
    );

    expect(screen.getByRole('checkbox', { name: /I have read and agree to/ })).not.toBeChecked();
    expect(screen.getAllByRole('link', { name: 'User Agreement' })).toHaveLength(2);
    expect(screen.getAllByRole('link', { name: 'Privacy Policy' })).toHaveLength(2);

    await user.type(screen.getByLabelText('Username'), 'alice');
    await user.type(screen.getByLabelText('Password'), 'password-1');
    await user.type(screen.getByLabelText('Confirm password'), 'password-1');
    await user.click(screen.getByRole('button', { name: 'Register an account' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Please read and accept the User Agreement and Privacy Policy first',
    );
  });

  it('associates registration validation errors with the form panel', async () => {
    const user = userEvent.setup();

    renderWithQuery(
      <MemoryRouter initialEntries={['/register']}>
        <LoginPage />
      </MemoryRouter>,
    );

    await user.type(screen.getByLabelText('用户名'), 'alice');
    await user.type(screen.getByLabelText('密码'), 'password-1');
    await user.type(screen.getByLabelText('确认密码'), 'password-2');
    await user.click(screen.getByRole('button', { name: '注册账号' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('两次输入的密码不一致');
    expect(screen.getByRole('tabpanel')).toHaveAttribute('aria-labelledby', 'auth-tab-register');
    expect(screen.getByRole('tabpanel').querySelector('form')).toHaveAttribute('aria-describedby', 'auth-error');
  });

  it('submits verified email and invitation fields through the BFF and returns to sign in', async () => {
    const user = userEvent.setup();
    const registration = vi.fn();
    server.use(
      http.get('/api/status', () => HttpResponse.json({ success: true, data: { ...defaultRegistrationPolicy, email_verification: true, email_domain_restriction_enabled: true, email_domain_whitelist: ['example.com'] } })),
      http.get('/api/verification', ({ request }) => {
        expect(new URL(request.url).searchParams.get('email')).toBe('alice@example.com');
        return HttpResponse.json({ success: true, message: 'verification code sent' });
      }),
      http.post('/api/user/register', async ({ request }) => {
        registration(await request.json());
        return HttpResponse.json({ success: true, data: { user_id: 8 } });
      }),
    );
    renderWithQuery(<MemoryRouter initialEntries={['/register?aff=invite-1']}><LoginPage /></MemoryRouter>);

    expect(await screen.findByText('允许的邮箱域名：example.com')).toBeInTheDocument();
    expect(screen.getByLabelText('邮箱')).toBeRequired();
    expect(screen.getByLabelText('邀请码（可选）')).toHaveValue('invite-1');
    await user.type(screen.getByLabelText('用户名'), 'alice');
    await user.type(screen.getByLabelText('密码'), 'password-1');
    await user.type(screen.getByLabelText('确认密码'), 'password-1');
    await user.type(screen.getByLabelText('邮箱'), 'alice@example.com');
    await user.click(screen.getByRole('button', { name: '发送验证码' }));
    expect(await screen.findByText('验证码已发送，请查收邮件。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /秒后可重发/ })).toBeDisabled();
    await user.type(screen.getByLabelText('邮箱验证码'), 'received-secret');
    await user.click(screen.getByRole('checkbox', { name: /我已阅读并同意/ }));
    await user.click(screen.getByRole('button', { name: '注册账号' }));

    await waitFor(() => expect(registration).toHaveBeenCalledOnce());
    expect(registration).toHaveBeenCalledWith({ username: 'alice', password: 'password-1', email: 'alice@example.com', aff_code: 'invite-1', verification_code: 'received-secret', turnstile_token: '' });
    await waitFor(() => expect(screen.getByRole('tab', { name: '登录' })).toHaveAttribute('aria-selected', 'true'));
    expect(screen.getByLabelText('密码')).toHaveValue('');
  });

  it('blocks unavailable registration policy and allows retry without affecting sign in', async () => {
    const user = userEvent.setup();
    let unavailable = true;
    server.use(http.get('/api/status', () => unavailable ? new HttpResponse(null, { status: 503 }) : HttpResponse.json({ success: true, data: { ...defaultRegistrationPolicy, registration_enabled: false } })));
    renderWithQuery(<MemoryRouter initialEntries={['/register']}><LoginPage /></MemoryRouter>);
    expect(await screen.findByText('注册策略暂不可用，请重试。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '注册账号' })).toBeDisabled();
    unavailable = false;
    await user.click(screen.getByRole('button', { name: '重试' }));
    expect(await screen.findByText('当前暂不开放注册。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '注册账号' })).toBeDisabled();
    await user.click(screen.getByRole('tab', { name: '登录' }));
    expect(screen.getByRole('button', { name: '登录' })).toBeEnabled();
    expect(screen.getByRole('link', { name: '忘记密码？' })).toHaveAttribute('href', '/forgot-password');
  });

  it('does not claim delivery succeeded after an email failure', async () => {
    const user = userEvent.setup();
    server.use(
      http.get('/api/status', () => HttpResponse.json({ success: true, data: { ...defaultRegistrationPolicy, email_verification: true } })),
      http.get('/api/verification', () => HttpResponse.json({ success: false, message: 'delivery unavailable' }, { status: 503 })),
    );
    renderWithQuery(<MemoryRouter initialEntries={['/register']}><LoginPage /></MemoryRouter>);
    await user.type(await screen.findByLabelText('邮箱'), 'alice@example.com');
    await user.click(screen.getByRole('button', { name: '发送验证码' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('delivery unavailable');
    expect(screen.queryByText('验证码已发送，请查收邮件。')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '发送验证码' })).toBeEnabled();
  });

  it('requires configured email delivery when verification is mandatory', async () => {
    server.use(http.get('/api/status', () => HttpResponse.json({ success: true, data: { ...defaultRegistrationPolicy, email_verification: true, email_delivery_configured: false } })));
    renderWithQuery(<MemoryRouter initialEntries={['/register']}><LoginPage /></MemoryRouter>);
    expect(await screen.findByText('邮件服务暂不可用，请联系管理员。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '发送验证码' })).toBeDisabled();
    expect(screen.getByRole('button', { name: '注册账号' })).toBeDisabled();
  });

  it('requires a fresh Turnstile token after expiry and after a rejected registration', async () => {
    const user = userEvent.setup();
    const renderWidget = vi.fn().mockReturnValue('widget-1');
    window.turnstile = { ready: callback => callback(), render: renderWidget, remove: vi.fn() };
    const register = vi.fn();
    server.use(
      http.get('/api/status', () => HttpResponse.json({ success: true, data: { ...defaultRegistrationPolicy, turnstile_check: true, turnstile_site_key: 'public-site-key' } })),
      http.post('/api/user/register', async ({ request }) => { register(await request.json()); return HttpResponse.json({ success: false, message: 'user already exists' }); }),
    );
    renderWithQuery(<MemoryRouter initialEntries={['/register']}><LoginPage /></MemoryRouter>);
    await waitFor(() => expect(renderWidget).toHaveBeenCalledOnce());
    await user.type(screen.getByLabelText('用户名'), 'alice');
    await user.type(screen.getByLabelText('密码'), 'password-1');
    await user.type(screen.getByLabelText('确认密码'), 'password-1');
    await user.click(screen.getByRole('checkbox', { name: /我已阅读并同意/ }));
    act(() => renderWidget.mock.calls[0][1].callback('expired-token'));
    act(() => renderWidget.mock.calls[0][1]['expired-callback']());
    await user.click(screen.getByRole('button', { name: '注册账号' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('请完成安全验证');
    expect(register).not.toHaveBeenCalled();
    act(() => renderWidget.mock.calls[0][1].callback('fresh-token'));
    await user.click(screen.getByRole('button', { name: '注册账号' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('用户名或邮箱已被使用');
    expect(register.mock.calls[0][0].turnstile_token).toBe('fresh-token');
    await waitFor(() => expect(renderWidget).toHaveBeenCalledTimes(2));
    await user.click(screen.getByRole('button', { name: '注册账号' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('请完成安全验证');
    expect(register).toHaveBeenCalledOnce();
  });

  it('requires verification for invitation rewards when ordinary registration does not require email', async () => {
    const user = userEvent.setup();
    renderWithQuery(<MemoryRouter initialEntries={['/register?aff=invite-1']}><LoginPage /></MemoryRouter>);
    expect(await screen.findByLabelText('邮箱验证码')).toBeRequired();
    expect(screen.getByLabelText('邮箱')).toBeRequired();
    await user.clear(screen.getByLabelText('邀请码（可选）'));
    expect(screen.queryByLabelText('邮箱验证码')).not.toBeInTheDocument();
    expect(screen.getByLabelText('邮箱（可选）')).not.toBeRequired();
  });

  it('explains unavailable invitation verification and allows registration after removing the invitation', async () => {
    const user = userEvent.setup();
    server.use(http.get('/api/status', () => HttpResponse.json({ success: true, data: { ...defaultRegistrationPolicy, email_delivery_configured: false } })));
    renderWithQuery(<MemoryRouter initialEntries={['/register?aff=invite-1']}><LoginPage /></MemoryRouter>);
    expect(await screen.findByRole('alert')).toHaveTextContent('邀请奖励需要验证邮箱；邮件服务不可用，请移除邀请码后注册。');
    expect(screen.getByRole('button', { name: '注册账号' })).toBeDisabled();
    await user.clear(screen.getByLabelText('邀请码（可选）'));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '注册账号' })).toBeEnabled();
  });
});


it('keeps the first factor challenge out of session storage until MFA succeeds', async () => {
  const user = userEvent.setup();
  server.use(
    http.post('/api/user/login', () => HttpResponse.json({ success: true, data: { mfa_required: true, challenge: 'mfa-only-challenge' } })),
    http.post('/api/user/security/login', async ({ request }) => {
      expect(await request.json()).toEqual({ challenge: 'mfa-only-challenge', code: 'recovery-code' });
      return HttpResponse.json({ token: 'complete-session' });
    }),
  );
  renderWithQuery(<MemoryRouter initialEntries={['/login']}><LoginPage /></MemoryRouter>);
  await user.type(screen.getByLabelText('用户名'), 'alice');
  await user.type(screen.getByLabelText('密码'), 'password123');
  await user.click(screen.getByRole('button', { name: '登录' }));
  const input = await screen.findByLabelText('验证码或恢复码');
  expect(localStorage.getItem('token')).toBeNull();
  expect(screen.queryByLabelText('密码')).not.toBeInTheDocument();
  await user.type(input, 'recovery-code');
  await user.click(screen.getByRole('button', { name: '登录' }));
  await waitFor(() => expect(localStorage.getItem('token')).toBe('complete-session'));
});


it('keeps the MFA challenge available by blocking locale remounts until the user returns to login', async () => {
  const user = userEvent.setup();
  renderWithQuery(<MemoryRouter initialEntries={['/login#mfa=memory-only-challenge']}><LoginPage /></MemoryRouter>);
  await screen.findByLabelText('验证码或恢复码');
  expect(screen.getByRole('button', { name: '切换至英文' })).toBeDisabled();
  await user.click(screen.getByRole('button', { name: '返回登录' }));
  expect(screen.getByRole('button', { name: '切换至英文' })).toBeEnabled();
});

it.each([{ kind: 'mfa', unmount: true }, { kind: 'oauth', unmount: true }, { kind: 'mfa', unmount: false }, { kind: 'oauth', unmount: false }])('ignores a late $kind response when its session changes (unmount=$unmount)', async ({ kind, unmount }) => {
  const user = userEvent.setup();
  let finish!: (response: AxiosResponse) => void;
  const reply = new Promise<AxiosResponse>(resolve => { finish = resolve; });
  const post = vi.spyOn(apiClient, 'post').mockReturnValue(reply);
  const view = renderWithQuery(<MemoryRouter initialEntries={[kind === 'mfa' ? '/login#mfa=old-challenge' : '/login#oauth=1']}><LoginPage /></MemoryRouter>);
  if (kind === 'mfa') {
    await user.type(await screen.findByLabelText('验证码或恢复码'), '123456');
    await user.click(screen.getByRole('button', { name: '登录' }));
  }
  await waitFor(() => expect(post).toHaveBeenCalledOnce());
  if (unmount) view.unmount();
  localStorage.setItem('token', 'later-session');
  await act(async () => { finish({ data: kind === 'oauth' ? { success: true, data: { token: 'stale-session' } } : { token: 'stale-session' } } as AxiosResponse); await reply; });
  expect(localStorage.getItem('token')).toBe('later-session');
  if (!unmount && kind === 'oauth') expect(screen.getByRole('button', { name: '登录' })).toBeEnabled();
});


it('recovers the login controls after an OAuth handoff error', async () => {
  vi.spyOn(apiClient, 'post').mockRejectedValue(new Error('OAuth handoff expired'));
  renderWithQuery(<MemoryRouter initialEntries={['/login#oauth=1']}><LoginPage /></MemoryRouter>);
  expect(await screen.findByRole('alert')).toHaveTextContent('OAuth handoff expired');
  expect(screen.getByRole('button', { name: '登录' })).toBeEnabled();
  expect(screen.getByRole('button', { name: '切换至英文' })).toBeEnabled();
});

it('exchanges an OAuth handoff once through StrictMode effect cleanup', async () => {
  const exchange = vi.fn();
  server.use(http.post('/api/user/security/oauth', () => {
    exchange();
    return HttpResponse.json({ success: true, data: { token: 'oauth-session' } });
  }));
  renderWithQuery(<StrictMode><MemoryRouter initialEntries={['/login#oauth=1']}><LoginPage /></MemoryRouter></StrictMode>);
  await waitFor(() => expect(localStorage.getItem('token')).toBe('oauth-session'));
  expect(exchange).toHaveBeenCalledOnce();
});

describe('LoginPage passkey sign-in', () => {
  beforeEach(() => {
    window.localStorage.clear();
    server.use(http.get('/api/status', () => HttpResponse.json({ success: true, data: defaultRegistrationPolicy })));
  });
  afterEach(() => { window.localStorage.clear(); });

  class FakePublicKeyCredential {
    id = 'cred-1';
    rawId = new Uint8Array([1, 2, 3]);
    type = 'public-key';
    response = {
      clientDataJSON: new Uint8Array([4]),
      attestationObject: new Uint8Array([5]),
      authenticatorData: new Uint8Array([6]),
      signature: new Uint8Array([7]),
      userHandle: null,
    };
    getClientExtensionResults() { return {}; }
  }

  function stubPasskeyPlatform() {
    const get = vi.fn(async () => new FakePublicKeyCredential());
    Object.defineProperty(navigator, 'credentials', { value: { create: vi.fn(), get }, configurable: true });
    Object.defineProperty(window, 'isSecureContext', { value: true, configurable: true });
    vi.stubGlobal('PublicKeyCredential', FakePublicKeyCredential);
    return get;
  }

  it('signs in with a passkey without a password', async () => {
    const user = userEvent.setup();
    const get = stubPasskeyPlatform();
    const bodies: Record<string, unknown> = {};
    server.use(
      http.post('/api/user/security/passkey/login/begin', async ({ request }) => {
        bodies.begin = await request.json();
        return HttpResponse.json({ options: JSON.stringify({ challenge: 'Y2hhbGxlbmdl', allowCredentials: [] }), ceremony: 'ceremony-1' });
      }),
      http.post('/api/user/security/passkey/login/complete', async ({ request }) => {
        bodies.complete = await request.json();
        return HttpResponse.json({ token: 'passkey-session' });
      }),
    );

    renderWithQuery(<MemoryRouter initialEntries={['/login']}><LoginPage /></MemoryRouter>);

    await user.type(screen.getByLabelText('用户名'), 'alice');
    await user.click(screen.getByRole('button', { name: '使用通行密钥登录' }));
    expect(screen.queryByLabelText('密码')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '继续' }));

    await waitFor(() => expect(window.localStorage.getItem('token')).toBe('passkey-session'));
    expect(get).toHaveBeenCalledOnce();
    expect(bodies.begin).toEqual({ username: 'alice' });
    const complete = bodies.complete as { challenge?: string; attestation?: string };
    expect(complete.challenge).toBe('ceremony-1');
    expect(JSON.parse(complete.attestation ?? '{}')).toMatchObject({ id: 'cred-1', type: 'public-key' });
  });

  it('shows a passkey error when Identity rejects the assertion', async () => {
    const user = userEvent.setup();
    stubPasskeyPlatform();
    server.use(
      http.post('/api/user/security/passkey/login/begin', () => HttpResponse.json({
        options: JSON.stringify({ challenge: 'Y2hhbGxlbmdl' }), ceremony: 'test-ceremony',
      })),
      http.post('/api/user/security/passkey/login/complete', () =>
        HttpResponse.json({ reason: 'MFA_INVALID' }, { status: 400 })),
    );
    renderWithQuery(<MemoryRouter initialEntries={['/login']}><LoginPage /></MemoryRouter>);
    await user.type(screen.getByLabelText('用户名'), 'alice');
    await user.click(screen.getByRole('button', { name: '使用通行密钥登录' }));
    await user.click(screen.getByRole('button', { name: '继续' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('通行密钥验证失败，请重新登录。');
  });

  it('keeps the password required for password sign-in', () => {
    stubPasskeyPlatform();
    renderWithQuery(<MemoryRouter initialEntries={['/login']}><LoginPage /></MemoryRouter>);
    expect(screen.getByLabelText('密码')).toBeRequired();
  });
});
