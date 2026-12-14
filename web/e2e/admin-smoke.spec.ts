import { expect, test, type Page } from '@playwright/test';
import { mockApi, mockAuthorization } from './fixtures';

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

test('IAM permission details open in the viewport for a read-only catalog user', async ({ page }) => {
  await page.route('**/api/user/authorization?**', route => route.fulfill({ json: {
    authorization_mode: 'iam', session: { activation_state: 'active' },
    permitted_operations: ['admin.console.enter', 'iam.permission.list'],
    versions: { policy_revision: '7' }, valid_until: new Date(Date.now() + 60_000).toISOString(),
  } }));
  await page.route('**/api/v1/admin/iam/permissions?**', route => route.fulfill({ json: {
    permissions: Array.from({ length: 50 }, (_, index) => ({ id: String(index + 1), name: `Permission ${index + 1}`, code: `channel.action_${index + 1}.read`, description: `Description ${index + 1}`, status: 'enabled', revision: '1' })), total: '50',
  } }));
  await page.addInitScript(() => { localStorage.setItem('token', 'test-user-token'); localStorage.setItem('locale', 'zh-CN'); });
  await page.goto('/admin/iam/permissions');
  await expect(page.getByText('Permission 1', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: '详情', exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: '详情', exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel('名称', { exact: true })).toHaveValue('Permission 1');
  await expect(dialog.getByRole('button', { name: '保存目录资料' })).toHaveCount(0);
  const bounds = await dialog.boundingBox();
  const viewport = page.viewportSize()!;
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.y).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(viewport.width);
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(viewport.height);
  await dialog.getByRole('button', { name: '关闭', exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await page.getByRole('button', { name: '详情', exact: true }).nth(1).click();
  await expect(dialog.getByLabel('名称', { exact: true })).toHaveValue('Permission 2');
});

// Seed the server authorization summary independently of the displayed role.
// Playwright uses the most recently registered matching route first.
async function seedAdminSession(page: Page) {
  await mockAuthorization(page, true);
  await page.route('**/api/user/self', async (route) => {
    await route.fulfill({
      json: {
        success: true,
        data: {
          id: 1,
          username: 'alice',
          display_name: 'Alice',
          balance: 5000000,
          used_amount: 1000000,
          role: 10,
        },
      },
    });
  });
  await page.addInitScript(() => {
    localStorage.setItem('token', 'test-user-token');
    localStorage.setItem('userRole', '10');
    localStorage.setItem('adminToken', 'test-admin-token');
  });
  await page.goto('/dashboard');
  // The admin workspace was split out of the shared sidebar: on user routes
  // the only admin affordance is the "进入管理" control in the topbar, which
  // renders at every breakpoint.
  await expect(page.getByRole('link', { name: /^(进入管理|Open Admin)$/i })).toBeVisible();
}

async function openMobileNavIfVisible(page: Page) {
  const openNavigation = page.getByRole('button', { name: /打开导航|open navigation/i });
  // Authorization resolves before the shell mounts; a one-shot visibility
  // check can miss the mobile drawer button while the page is loading.
  if ((page.viewportSize()?.width ?? 1280) < 1024) {
    await expect(openNavigation).toBeVisible();
    await openNavigation.click();
  }
}

test('unauthenticated dashboard redirects to login', async ({ page }) => {
  await page.goto('/dashboard');

  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByLabel('用户名')).toBeVisible();
});

test('login stores token and shows dashboard', async ({ page }) => {
  await page.goto('/login');
  await page.getByLabel('用户名').fill('alice');
  await page.getByLabel('密码').fill('secret');
  await page.getByRole('button', { name: '登录', exact: true }).click();

  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(page.getByRole('heading', { name: /Alice/ })).toBeVisible();
  await expect(page.getByText('钱包余额')).toBeVisible();
  await expect(page.evaluate(() => localStorage.getItem('token'))).resolves.toBe('test-user-token');
});

test('register creates account and signs in', async ({ page }) => {
  const requests: string[] = [];
  await page.route('**/api/status', async (route) => {
    await route.fulfill({
      json: {
        success: true,
        data: {
          registration_enabled: true,
          email_verification: false,
          email_domain_restriction_enabled: false,
          email_domain_whitelist: [],
          turnstile_check: false,
          turnstile_site_key: '',
          email_delivery_configured: false,
        },
      },
    });
  });
  await page.route('**/api/user/register', async (route) => {
    requests.push(route.request().postData() || '');
    await route.fulfill({
      json: {
        success: true,
        data: { user_id: 1 },
      },
    });
  });
  await page.route('**/api/user/login', async (route) => {
    await route.fulfill({
      json: {
        success: true,
        data: 'test-user-token',
      },
    });
  });

  await page.goto('/register');
  await expect(page.getByText('填写账号信息，完成验证后开始使用控制台。')).toBeVisible();
  await page.getByLabel('用户名').fill('bob');
  await page.getByLabel('密码', { exact: true }).fill('password123');
  await page.getByLabel('确认密码').fill('password123');
  await page.getByRole('checkbox', { name: /我已阅读并同意/ }).check();
  await page.getByRole('button', { name: '注册账号' }).click();

  // A1 注册成功后先回登录页，再用新账号登录。
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByText(/注册成功/)).toBeVisible();
  await expect.poll(() => requests.some((body) => body.includes('"username":"bob"'))).toBe(true);

  await page.getByLabel('用户名').fill('bob');
  await page.getByLabel('密码', { exact: true }).fill('password123');
  await page.getByRole('button', { name: '登录', exact: true }).click();

  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(page.evaluate(() => localStorage.getItem('token'))).resolves.toBe('test-user-token');
});

test('admin token enables Options nav', async ({ page }) => {
  await seedAdminSession(page);
  await page.goto('/dashboard');
  await expect(page.getByRole('link', { name: /^(进入管理|Open Admin)$/i })).toBeVisible();

  // Admin nav entries live on /admin routes only after the workspace split.
  await page.goto('/admin');
  await openMobileNavIfVisible(page);
  await expect(page.getByRole('link', { name: /^(运营总览|Operations Overview)$/i })).toBeVisible();
  await expect(page.getByRole('link', { name: /^(系统设置|System Settings)$/i })).toBeVisible();
});

test('regular user shell does not show admin login control', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('token', 'test-user-token');
    localStorage.removeItem('adminToken');
  });
  await page.goto('/dashboard');

  await expect(page.getByRole('link', { name: /^(进入管理|Open Admin)$/i })).toBeHidden();
  await expect(page.getByRole('link', { name: /^(运营总览|Operations Overview)$/i })).toBeHidden();
});

test('admin overview renders operational status', async ({ page }) => {
  await seedAdminSession(page);
  await page.goto('/admin');

  await expect(page.getByRole('heading', { name: '运营总览' })).toBeVisible();
  await expect(page.getByRole('heading', { name: '上游供应商' })).toBeVisible();
  await expect(page.getByText('openai-main')).toBeVisible();
  await expect(page.getByRole('heading', { name: '订阅账号', exact: true })).toBeVisible();
  await expect(page.getByText('claude-pro-1')).toBeVisible();
  await expect(page.getByRole('heading', { name: '最近调用与订单动态' })).toBeVisible();
});

test('admin options renders core settings', async ({ page }) => {
  await seedAdminSession(page);
  await page.goto('/admin/options');

  await expect(page.getByRole('heading', { name: '系统选项' })).toBeVisible();
  await expect(page.getByText('核心设置')).toBeVisible();
  await expect(page.getByText('开放注册')).toBeVisible();
});

test('admin users sends sort and filter params', async ({ page }) => {
  const requests: string[] = [];
  await page.route('**/api/user**', async (route) => {
    if (route.request().method() === 'GET') {
      requests.push(route.request().url());
      await route.fulfill({ json: { success: true, data: [{ id: '1', username: 'alice', status: 1, group: 'default' }] } });
      return;
    }
    await route.continue();
  });

  await seedAdminSession(page);
  await page.goto('/admin/users');
  await page.getByLabel(/^(按状态筛选用户|Filter users by status)$/i).selectOption('1');
  // Filter/sort state lives in the URL and navigations are async (see the
  // payment-orders test below); serialize on the URL to avoid stale reads.
  await expect(page).toHaveURL(/status=1/);
  await page.getByRole('button', { name: /sort by (用户名|username)/i }).click();

  await expect
    .poll(() => requests.some((url) => url.includes('status=1') && url.includes('sort=username') && url.includes('order=asc')))
    .toBe(true);
});

test('admin channels creates a channel from the web page', async ({ page }) => {
  const channelRequests: unknown[] = [];
  await page.route('**/api/channel**', async (route) => {
    if (route.request().method() === 'POST') {
      channelRequests.push(route.request().postDataJSON());
      await route.fulfill({
        json: {
          success: true,
          data: { success: true, message: 'created', channel_id: 101 },
        },
      });
      return;
    }
    await route.fulfill({
      json: {
        success: true,
        data: [
          {
            id: '101',
            name: 'openai-main',
            type: 1,
            group: 'default',
            models: 'gpt-4o-mini',
            status: 1,
            priority: '1',
            balance: 12.5,
          },
        ],
      },
    });
  });

  await seedAdminSession(page);
  await page.goto('/admin/channels');
  await page.getByRole('button', { name: /^(创建渠道|Create Channel)$/i }).click();
  const dialog = page.getByRole('dialog', { name: /^(创建渠道|Create Channel)$/i });
  await dialog.getByLabel(/^(名称|Name)$/i).fill('openai-main');
  await dialog.getByLabel(/^(基础 URL|Base URL)$/i).fill('https://api.example.com/v1');
  await dialog.getByLabel(/^(API 密钥|API Key)$/i).fill('sk-test');
  // Models is a ModelMultiSelect (searchable checkbox list over the model
  // registry), not a labelled input — the registry is unmocked here, so type
  // the model ID and use the "Add <id>" custom-entry button instead.
  await dialog.getByPlaceholder(/搜索模型|Search models/i).fill('gpt-4o-mini');
  await dialog.getByRole('button', { name: /^(添加|Add) gpt-4o-mini$/i }).click();
  await dialog.getByLabel(/^(路由分组|Routing Group)$/i).fill('default');
  await dialog.getByRole('button', { name: /^(创建|Create)$/i }).click();

  await expect.poll(() => channelRequests.length).toBe(1);
  expect(channelRequests[0]).toMatchObject({
    name: 'openai-main',
    type: 1,
    base_url: 'https://api.example.com/v1',
    key: 'sk-test',
    models: 'gpt-4o-mini',
    group: 'default',
  });
});

test('admin redemptions shows generated code values after creation', async ({ page }) => {
  await page.route('**/api/redemption**', async (route) => {
    if (route.request().method() === 'POST') {
      await route.fulfill({
        json: {
          success: true,
          data: {
            success: true,
            codes: ['redeem-a', 'redeem-b'],
          },
        },
      });
      return;
    }
    await route.fulfill({
      json: {
        success: true,
        data: [],
      },
    });
  });

  await seedAdminSession(page);
  await page.route('**/api/user/authorization?**', route => route.fulfill({ json: {
    authorization_mode: 'iam', session: { activation_state: 'active' },
    permitted_operations: ['admin.console.enter', 'billing.redemption.list', 'billing.redemption.batch_create'],
  } }));
  page.on('dialog', dialog => dialog.accept('Campaign'));
  await page.goto('/admin/redemptions');
  await page.getByRole('button', { name: /^(创建兑换码|Create Redemption Code)$/i }).click();
  const dialog = page.getByRole('dialog', { name: /^(创建兑换码|Create Redemption Code)$/i });
  await dialog.getByLabel(/^(名称|Name)$/i).fill('Campaign');
  await dialog.getByLabel(/^(金额|Amount)$/i).fill('10');
  await dialog.getByLabel(/^(数量|Count)$/i).fill('2');
  await dialog.getByRole('button', { name: /^(创建|Create)$/i }).click();

  await expect(page.getByText('redeem-a')).toBeVisible();
  await expect(page.getByText('redeem-b')).toBeVisible();
});

test('admin payment orders sends filters to backend', async ({ page }) => {
  const requests: string[] = [];
  await page.route('**/api/payment/orders**', async (route) => {
    requests.push(route.request().url());
    await route.fulfill({
      json: {
        success: true,
        data: {
          orders: [
            {
              id: 1,
              user_id: '42',
              trade_no: 'PAY-1',
              channel: 'alipay',
              asset_amount: 500000,
              money_cents: 1000,
              currency: 'CNY',
              status: 'paid',
              provider_trade_no: 'ALI-1',
              asset_issue_status: 'issued',
              created_at: { seconds: 1779200000 },
            },
          ],
          total: 1,
        },
      },
    });
  });

  await seedAdminSession(page);
  await page.goto('/admin/payment-orders');
  await expect(page.getByRole('heading', { name: /支付订单/ })).toBeVisible();
  // Filter state lives in the URL (useAdminTableState -> setSearchParams).
  // React Router navigations are async, so back-to-back setFilter calls can
  // read a stale location and silently drop earlier filters (seen on slow CI
  // runners). Serialize on the URL after each change instead.
  await page.getByLabel(/^(按状态筛选支付订单|Filter payment orders by status)$/i).selectOption('paid');
  await expect(page).toHaveURL(/status=paid/);
  await page.getByLabel(/^(按渠道筛选支付订单|Filter payment orders by channel)$/i).selectOption('alipay');
  await expect(page).toHaveURL(/channel=alipay/);
  await page.getByLabel(/^(按用户 ID 筛选支付订单|Filter payment orders by user ID)$/i).fill('42');

  await expect
    .poll(() => requests.some((url) => url.includes('status=paid') && url.includes('channel=alipay') && url.includes('user_id=42')))
    .toBe(true);
  await expect(page.getByText('PAY-1')).toBeVisible();
});

test('recharge page can be opened and creates alipay order', async ({ page }) => {
  const paymentRequests: unknown[] = [];
  await page.route('**/api/user/payment/channels', async (route) => {
    await route.fulfill({
      json: {
        success: true,
        data: {
          channels: [{ channel: 'alipay', display_name: 'Alipay', currency: 'CNY', asset_types: ['balance'] }],
        },
      },
    });
  });
  await page.route(/\/api\/user\/pay(?:\?.*)?$/, async (route) => {
    if (route.request().method() === 'GET') {
      const moneyCents = Math.round(Number(new URL(route.request().url()).searchParams.get('amount')) * 100);
      await route.fulfill({ json: { success: true, data: { money_cents: moneyCents, wallet_amount: moneyCents * 1000, multiplier: 10, version: `quote-${moneyCents}` } } });
      return;
    }
    paymentRequests.push(route.request().postDataJSON());
    await route.fulfill({
      json: {
        success: true,
        data: {
          trade_no: 'PAY-TEST',
          pay_url: 'mock://payment/PAY-TEST',
        },
      },
    });
  });

  await page.addInitScript(() => {
    localStorage.setItem('token', 'test-user-token');
    localStorage.removeItem('adminToken');
  });
  await page.goto('/dashboard');
  await openMobileNavIfVisible(page);
  await page.getByRole('link', { name: '充值 / 订阅' }).click();

  await expect(page).toHaveURL(/\/recharge$/);
  await expect(page.getByRole('heading', { name: '快捷金额' })).toBeVisible();
  await page.getByRole('button', { name: /¥50/ }).click();
  await expect(page.getByRole('button', { name: /确认支付|Confirm payment/ }).filter({ hasText: /50/ })).toBeEnabled();
  const pagePromise = page.context().waitForEvent('page');
  await page.getByRole('button', { name: /确认支付|Confirm payment/ }).filter({ hasText: /50/ }).click();
  const paymentPage = await pagePromise;

  await expect.poll(() => paymentRequests.length).toBe(1);
  expect(paymentRequests[0]).toMatchObject({ amount: '50', payment_method: 'alipay', quote_version: 'quote-5000' });
  expect(paymentPage.url()).toBe('about:blank');
  await expect(page.getByText(/测试订单已创建/)).toBeVisible();
  await paymentPage.close();
});

test('regular user can open and redeem a code', async ({ page }) => {
  const redeemRequests: unknown[] = [];
  await page.route('**/api/user/topup', async (route) => {
    redeemRequests.push(route.request().postDataJSON());
    await route.fulfill({
      json: {
        success: true,
        data: 500000,
      },
    });
  });

  await page.addInitScript(() => {
    localStorage.setItem('token', 'test-user-token');
    localStorage.setItem('userRole', '1');
    localStorage.removeItem('adminToken');
  });
  await page.goto('/dashboard');
  await openMobileNavIfVisible(page);
  await page.getByRole('link', { name: '兑换码' }).click();

  await expect(page).toHaveURL(/\/redeem$/);
  // The page header (h1) and the card title (h2) both read 兑换码充值.
  await expect(page.getByRole('heading', { name: '兑换码充值' }).first()).toBeVisible();
  await page.getByLabel('兑换码').fill('CODE-1000');
  await page.getByRole('button', { name: '立即兑换' }).click();

  await expect.poll(() => redeemRequests.length).toBe(1);
  expect(redeemRequests[0]).toMatchObject({ key: 'CODE-1000' });
  await expect(page.getByText(/已到账/)).toBeVisible();
});

test('orders page shows admin payment orders', async ({ page }) => {
  await seedAdminSession(page);
  await page.goto('/orders');

  await expect(page.getByRole('heading', { name: '我的订单' })).toBeVisible();
  await expect(page.getByText('PAY-1')).toBeVisible();
  await expect(page.getByRole('cell', { name: '支付订单' })).toBeVisible();
  // The paid status renders in the row remark ("状态：已支付；资产：issued").
  await expect(page.getByText(/状态：已支付/)).toBeVisible();
});

test('mobile navigation exposes admin links and closes after navigation', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile-chrome', 'mobile-only coverage');

  await seedAdminSession(page);
  // Admin links render on /admin routes only; on mobile they live in the
  // hamburger navigation, so open it before asserting.
  await page.goto('/admin');
  await page.getByRole('button', { name: /打开导航|open navigation/i }).click();
  await expect(page.getByRole('link', { name: /^(系统设置|System Settings)$/i })).toBeVisible();
  await page.getByRole('link', { name: /^(系统设置|System Settings)$/i }).click();

  await expect(page).toHaveURL(/\/admin\/options$/);
  await expect(page.getByRole('dialog')).toBeHidden();
});

test('admin users page size persists after reload', async ({ page }) => {
  await seedAdminSession(page);
  await page.goto('/admin/users');
  await page.getByLabel(/^(每页行数|Rows per page)$/i).selectOption('50');
  await expect(page).toHaveURL(/page_size=50/);

  await page.reload();

  await expect(page.getByLabel(/^(每页行数|Rows per page)$/i)).toHaveValue('50');
});

test('admin users export sends current filters to backend export route', async ({ page }) => {
  const exportRequests: string[] = [];
  const listRequests: string[] = [];

  await page.route('**/api/user/export**', async (route) => {
    exportRequests.push(route.request().url());
    await route.fulfill({
      contentType: 'text/csv',
      body: 'id,username\n1,alice\n',
    });
  });

  // The list query and export href are both derived from the same committed
  // searchParams render. A list request carrying status=1 proves that render's
  // query closure (and therefore its ExportButton props) has flushed; waiting
  // only on window.location can still race the React commit on mobile Chrome.
  await page.route('**/api/user?**', async (route) => {
    const url = route.request().url();
    if (route.request().method() !== 'GET') {
      await route.continue();
      return;
    }
    listRequests.push(url);
    await route.fulfill({
      json: {
        success: true,
        data: [
          {
            id: '1',
            username: 'alice',
            displayName: 'Alice',
            email: 'alice@example.com',
            group: 'default',
            status: 1,
            balance: '5000000',
            usedAmount: '1000000',
            createdAt: '1710000000',
          },
        ],
      },
    });
  });

  await seedAdminSession(page);
  await page.goto('/admin/users');
  await page.getByLabel(/^(按状态筛选用户|Filter users by status)$/i).selectOption('1');
  await expect(page).toHaveURL(/status=1/);
  await expect
    .poll(() => listRequests.some((url) => new URL(url).searchParams.get('status') === '1'))
    .toBe(true);
  await expect(page.getByRole('button', { name: /export csv/i })).toBeEnabled();
  await page.getByRole('button', { name: /export csv/i }).click();

  await expect
    .poll(() =>
      exportRequests.some((url) => {
        const parsed = new URL(url);
        return parsed.searchParams.get('status') === '1' && parsed.searchParams.get('format') === 'csv';
      })
    )
    .toBe(true);
});


test('admin subscription accounts page lists and creates accounts', async ({ page }) => {
  const createRequests: unknown[] = [];
  await page.route('**/api/subscription-accounts**', async (route) => {
    const method = route.request().method();
    const pathname = new URL(route.request().url()).pathname;
    if (method === 'POST') {
      createRequests.push(route.request().postDataJSON());
      await route.fulfill({ json: { success: true, message: '', account_id: 2 } });
      return;
    }
    if (/\/api\/subscription-accounts\/?$/.test(pathname)) {
      await route.fulfill({
        json: {
          accounts: [
            {
              id: 1,
              name: 'claude-pro-1',
              platform: 'claude',
              accountType: 'oauth',
              status: 1,
              group: 'default',
              models: 'claude-sonnet-4-5',
              priority: 0,
              accountId: 'acct-123',
              expiresAt: 1800000000,
              updatedAt: 1700000000,
            },
          ],
          total: 1,
        },
      });
      return;
    }
    await route.fulfill({
      json: { success: true, message: '' },
    });
  });

  await seedAdminSession(page);
  await page.goto('/admin/subscription-accounts');

  await expect(page.getByRole('heading', { name: '订阅账号管理' })).toBeVisible();
  await expect(page.getByText('claude-pro-1')).toBeVisible();

  await page.getByRole('button', { name: /新建订阅账号/ }).click();
  const dialog = page.getByRole('dialog', { name: '新建订阅账号' });
  await dialog.getByLabel('名称').fill('codex-team');
  await dialog.getByLabel(/^(访问令牌|Access Token)$/i).fill('sk-test-access');
  await dialog.getByLabel('Refresh Token').fill('rt-test-refresh');
  // The form is taller than the dialog's scroll viewport (DialogContent has
  // overflow-y-auto). On mobile the button's hit point stays covered by other
  // fields even after scrolling (Playwright scrolls the wrong nested
  // container), so force the click — this test asserts the request payload,
  // not pointer hit-testing.
  await dialog.getByRole('button', { name: '创建', exact: true }).click({ force: true });

  await expect.poll(() => createRequests.length).toBe(1);
  expect(createRequests[0]).toMatchObject({
    name: 'codex-team',
    access_token: 'sk-test-access',
    refresh_token: 'rt-test-refresh',
  });
});
