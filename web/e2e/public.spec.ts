import type { Page } from '@playwright/test';
import { expect, test } from './support/test';

/** Scrolls through the page so every IntersectionObserver stage has fired. */
async function scrollThrough(page: Page) {
  await page.evaluate(async () => {
    const step = window.innerHeight * 0.7;
    for (let y = 0; y < document.documentElement.scrollHeight; y += step) {
      window.scrollTo(0, y);
      await new Promise((resolve) => setTimeout(resolve, 40));
    }
    window.scrollTo(0, 0);
  });
}

async function horizontalOverflow(page: Page): Promise<number> {
  return page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
}

test.describe('public pages', () => {
  test('landing page is honest about what exists', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(
      'Know your money.Share it fairly.Keep it private.',
    );
    await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1);

    const main = page.locator('#main');
    const text = (await main.textContent()) ?? '';
    // No social proof that does not exist, no store badges, no prices.
    expect(text).not.toMatch(/trusted by|testimonial|★|App Store|Google Play|download the app/i);
    expect(text).not.toMatch(/\d[\d,]*\s*(k|\+)?\s*(users|customers|downloads)/i);
    expect(text).not.toMatch(/\/month|per month|pricing|premium plan/i);
    // No claims of features that are not built.
    expect(text).not.toMatch(/link(s|ed)? your bank|connect(s|ed)? your bank|AI assistant helps/i);
    expect(text).not.toMatch(/push notification/i);
    // What is not there is said plainly.
    await expect(
      main.getByText('Bank linking is not available yet', { exact: false }),
    ).toBeVisible();
    // Every demo is labelled as an example.
    expect(await main.getByText('Example figures, not real data.').count()).toBeGreaterThanOrEqual(
      9,
    );
    // Decorative demos are hidden from assistive technology and hold no controls.
    expect(await main.locator('[aria-hidden="true"] .ld-sat').count()).toBe(3);
    expect(text).not.toMatch(/paid (via|with|through) Montra/i);
    for (const demo of await main.locator('.ld-demo, .ld-split-visual').all()) {
      await expect(demo).toHaveAttribute('aria-hidden', 'true');
      await expect(demo.locator('a, button, input')).toHaveCount(0);
    }
    // Real app screens: described, lazy, sized, captioned honestly.
    // Wide layouts: the pinned phone's one visible screen (in-chapter phones are
    // hidden); narrow layouts: one phone per chapter. The hero's device is a
    // described, aria-hidden composition.
    const screens = main.getByRole('img', { name: /screen/ });
    const wideLayout = (page.viewportSize()?.width ?? 0) >= 1024;
    expect(await screens.count()).toBe(wideLayout ? 1 : 8);
    for (const image of await screens.all()) {
      await expect(image).toHaveAttribute('width', '390');
      await expect(image).toHaveAttribute('height', '870');
      await expect(image).toHaveAttribute(
        'src',
        /\/landing\/app\/[a-z-]+-(light|dark)(-hi)?\.png$/,
      );
    }
    expect(
      await main.getByText('Screens from the Android app, with example data.').count(),
    ).toBeGreaterThanOrEqual(1);
    // The hero phone cycles screens with a visible pause control; the composition is described in text.
    const pauseScreens = page.getByRole('button', { name: 'Pause app screens' });
    await expect(pauseScreens).toBeAttached();
    await pauseScreens.focus();
    await expect(pauseScreens).toBeFocused();
    await expect(pauseScreens).toBeVisible();
    await expect(page.locator('.ld-cycle-dots')).toHaveCount(0);
    await expect(page.locator('.ld-hero .ld-phone-img[data-active]')).toHaveCount(1);
    await expect(
      page.locator('.ld-hero .ld-device-wrap').locator('xpath=ancestor::*[@aria-hidden="true"]'),
    ).toHaveCount(1);
    // The calls to action go to the real routes.
    await expect(
      page.getByRole('link', { name: 'Create your free account' }).first(),
    ).toHaveAttribute('href', '/sign-up');
    await expect(page.getByRole('link', { name: 'Sign in' }).first()).toHaveAttribute(
      'href',
      '/sign-in',
    );
  });

  test('landing page is keyboard friendly and reveals FAQ answers', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();

    await page.keyboard.press('Tab');
    const skip = page.getByRole('link', { name: 'Skip to main content' });
    await expect(skip).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.locator('#main')).toBeFocused();

    // Tab from the main region reaches the top bar: the logo, then the theme toggle.
    await page.keyboard.press('Tab');
    await expect(page.getByRole('link', { name: /Montra.*\(home\)/ })).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(page.getByRole('button', { name: /Switch to (dark|light) theme/ })).toBeFocused();
    const first = page.getByRole('link', { name: 'Create your free account' }).first();
    await first.focus();
    await expect(first).toBeFocused();

    // Questions are buttons: Enter and Space toggle them, focus stays put.
    const bank = page.getByRole('button', { name: 'Does Montra connect to my bank?' });
    await bank.scrollIntoViewIfNeeded();
    await bank.focus();
    await expect(bank).toHaveAttribute('aria-expanded', 'false');
    await page.keyboard.press('Enter');
    await expect(bank).toHaveAttribute('aria-expanded', 'true');
    await expect(
      page.getByText('Not yet. You add transactions by hand', { exact: false }),
    ).toBeVisible();
    await expect(bank).toBeFocused();
    await page.keyboard.press('Space');
    await expect(bank).toHaveAttribute('aria-expanded', 'false');
    await expect(
      page.getByText('Not yet. You add transactions by hand', { exact: false }),
    ).toBeHidden();

    const ai = page.getByRole('button', { name: 'Is there an AI assistant?' });
    await ai.click();
    await expect(page.getByText('Not in this version.', { exact: false })).toBeVisible();

    // The ticker can be paused from the keyboard.
    const pause = page.getByRole('button', { name: 'Pause ticker' });
    await pause.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('button', { name: 'Play ticker' })).toBeFocused();
  });

  test('landing page fits the screen and switches to Hindi with the visible toggle', async ({
    page,
  }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await scrollThrough(page);
    expect(await horizontalOverflow(page)).toBe(0);

    const toggle = page.getByRole('group', { name: 'Language' });
    await toggle.getByRole('button', { name: 'हिन्दी' }).click();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(
      'पैसा समझो।बराबर बाँटो।निजी रखो।',
    );
    await expect(page.locator('html')).toHaveAttribute('lang', 'hi');
    // The group's own label follows the language too.
    await expect(
      page.getByRole('group', { name: 'भाषा' }).getByRole('button', { name: 'हिन्दी' }),
    ).toHaveAttribute('aria-pressed', 'true');
    await expect(page.getByRole('button', { name: 'क्या इसमें AI असिस्टेंट है?' })).toBeVisible();
    await scrollThrough(page);
    expect(await horizontalOverflow(page)).toBe(0);

    // The choice persists like the header preference does.
    await page.reload();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(
      'पैसा समझो।बराबर बाँटो।निजी रखो।',
    );
    await page
      .getByRole('group', { name: 'भाषा' })
      .getByRole('button', { name: 'English' })
      .click();
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Know your money.');
  });

  test('landing page theme toggle switches, persists and applies before first paint', async ({
    page,
  }) => {
    await page.emulateMedia({ colorScheme: 'light' });
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    const toDark = page.getByRole('button', { name: 'Switch to dark theme' });
    await expect(toDark).toHaveAttribute('aria-pressed', 'false');
    await expect(page.locator('html')).not.toHaveAttribute('data-theme', /./);

    await toDark.click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    const toLight = page.getByRole('button', { name: 'Switch to light theme' });
    await expect(toLight).toHaveAttribute('aria-pressed', 'true');
    const box = await toLight.boundingBox();
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(24);
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(24);
    // The canvas really changed (dark tokens), not only an attribute.
    const canvas = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(canvas).toBe('rgb(10, 15, 13)');

    // Kept across a reload and applied by theme-init.js before the app renders.
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    expect(await page.evaluate(() => window.localStorage.getItem('montra.theme'))).toBe('dark');
    await expect(page.getByRole('button', { name: 'Switch to light theme' })).toBeVisible();
    // Exactly one theme control and one language control on the landing page: the
    // public header (links, sign-in, preferences menu) is not rendered on this route.
    await expect(page.getByRole('button', { name: 'Display and language' })).toHaveCount(0);
    await expect(page.getByRole('banner')).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Sign in' })).toHaveCount(2);
    expect(await page.locator('[aria-label="Switch to light theme"]').count()).toBe(1);
    await expect(page.getByRole('group', { name: 'Language' })).toHaveCount(1);

    // Other public pages keep the header menu, and it agrees with the page toggle.
    await page
      .getByRole('navigation', { name: 'Learn more' })
      .getByRole('link', { name: 'Privacy' })
      .click();
    await expect(page).toHaveURL(/\/privacy$/);
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await page.getByRole('button', { name: 'Display and language' }).click();
    await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await page.keyboard.press('Escape');
    await page.goBack();
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();

    // Keyboard: Space toggles it back; Hindi label follows the language.
    await page.getByRole('button', { name: 'Switch to light theme' }).focus();
    await page.keyboard.press('Space');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
    await page
      .getByRole('group', { name: 'Language' })
      .getByRole('button', { name: 'हिन्दी' })
      .click();
    await expect(page.getByRole('button', { name: 'डार्क थीम पर जाएँ' })).toBeVisible();
  });

  test('pinned phone follows the chapters, cards flip, nav and progress track the scroll', async ({
    page,
    isMobile,
  }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    const wide = (page.viewportSize()?.width ?? 0) >= 1024 && !isMobile;

    // The hero phone advances to the next screen on its own after a few seconds.
    await expect(page.locator('.ld-hero .ld-phone-img[data-active]')).toHaveAttribute(
      'data-screen',
      'home',
    );
    await expect(page.locator('.ld-hero .ld-phone-img[data-active]')).toHaveAttribute(
      'data-screen',
      'budget',
      { timeout: 8000 },
    );

    // Progress line grows with the scroll.
    const progress = page.locator('.ld-progress');
    const before = await progress.evaluate((el) => getComputedStyle(el).transform);
    await page.locator('#budgets-title').scrollIntoViewIfNeeded();
    await expect(page.locator('#budgets')).toBeInViewport();
    await expect
      .poll(async () => progress.evaluate((el) => getComputedStyle(el).transform))
      .not.toBe(before);

    if (wide) {
      const pin = page.locator('.ld-chapters-pin .ld-pin');
      await expect(pin).toBeVisible();
      await expect(pin).toHaveAttribute('data-screen', 'budget');
      await expect(pin.locator('img[data-active]')).toHaveAttribute('src', /budget-light\.png$/);
      await page.locator('#groups-title').scrollIntoViewIfNeeded();
      await expect(pin).toHaveAttribute('data-screen', 'group');
      // One visible, described screenshot at a time; the rest hidden from AT.
      await expect(pin.locator('img[data-active]')).toHaveCount(1);
      await expect(pin.locator('img:not([data-active])[aria-hidden="true"]')).toHaveCount(7);
      // In-chapter phones are for narrow screens only.
      await expect(page.locator('#budgets .ld-chapter-phone')).toBeHidden();
    } else {
      await expect(page.locator('.ld-chapters-pin')).toBeHidden();
      await expect(page.locator('#budgets .ld-chapter-phone img')).toHaveAttribute(
        'src',
        /budget-light\.png$/,
      );
    }

    // The receipt split: scrolling through the pinned track tears the bill into four
    // strips with exact shares, then stamps each one and lands on "All settled."
    const split = page.locator('#split');
    const settled = split.locator('.ld-split-head--settled .ld-split-h-in');
    const pinned = (page.viewportSize()?.width ?? 0) >= 768;
    if (pinned) {
      const progressTo = async (fraction: number) => {
        await page.evaluate((f) => {
          const el = document.getElementById('split');
          if (!el) return;
          const top = el.getBoundingClientRect().top + window.scrollY;
          const range = el.offsetHeight - window.innerHeight;
          window.scrollTo(0, top + range * f);
        }, fraction);
        await page.waitForTimeout(350);
      };
      await progressTo(0.05);
      await expect(split.locator('.ld-split-head--one .ld-split-h-in')).toHaveCSS('opacity', '1');
      await expect(settled).toHaveCSS('opacity', '0');
      await progressTo(0.5);
      await expect(split.locator('.ld-split-head--four .ld-split-h-in')).toHaveCSS('opacity', '1');
      await expect
        .poll(async () =>
          split
            .locator('.ld-strip')
            .first()
            .evaluate((el) => getComputedStyle(el).transform),
        )
        .not.toBe('none');
      await progressTo(1);
      await expect(settled).toHaveCSS('opacity', '1');
      for (const stamp of await split.locator('.ld-split-stamp').all()) {
        await expect(stamp).toHaveCSS('opacity', '1');
      }
    } else {
      await split.scrollIntoViewIfNeeded();
      await expect(settled).toBeVisible();
      await expect(split.locator('.ld-split-stamp').first()).toHaveCSS('opacity', '1');
    }
    // The step-by-step figures are the screen-reader equivalent only.
    await expect(split.locator('ol.sr-only li')).toHaveCount(3);
    await expect(split.locator('ol.sr-only')).toContainText('Kabir ₹1,200.25');
    await expect(split.getByText('Example figures, not real data.')).toBeVisible();

    // Privacy bento: six promise tiles with visible proof, a described diagram, no buttons.
    const privacy = page.locator('#privacy');
    await privacy.scrollIntoViewIfNeeded();
    await expect(privacy.getByRole('heading', { level: 3 })).toHaveCount(6);
    await expect(privacy.getByRole('button')).toHaveCount(0);
    await expect(privacy.locator('svg.ld-flow')).toHaveAttribute('aria-hidden', 'true');
    await expect(privacy.getByText('Your data stays yours')).toBeVisible();
    await expect(privacy.getByText(/row-level security/)).toBeVisible();
  });

  for (const mode of ['os', 'account'] as const) {
    test(`landing page shows final states with reduced motion (${mode} setting)`, async ({
      page,
    }) => {
      if (mode === 'os') {
        await page.emulateMedia({ reducedMotion: 'reduce' });
      } else {
        await page.addInitScript(() => {
          window.localStorage.setItem('montra.display', 'motion=reduce');
        });
      }
      await page.goto('/');
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
      if (mode === 'account') {
        await expect(page.locator('html')).toHaveAttribute('data-motion', 'reduce');
      }
      // Without scrolling, everything below the fold is already in its end state.
      const states = await page.evaluate(() => {
        const style = (selector: string) => {
          const element = document.querySelector<HTMLElement>(selector);
          if (!element) return null;
          const computed = getComputedStyle(element);
          return {
            opacity: computed.opacity,
            transform: computed.transform,
            anim: computed.animationName,
          };
        };
        return {
          heading: style('#groups-title'),
          fill: style('#budgets .ld-meter-fill'),
          stamp: style('#groups .ld-stamp'),
          strike: (() => {
            const none = document.querySelector('.ld-none');
            return none ? getComputedStyle(none, '::after').transform : null;
          })(),
          ticker: style('.ld-ticker-track'),
          splitHeight: document.getElementById('split')?.offsetHeight ?? 0,
          splitSettled: style('.ld-split-head--settled .ld-split-h-in'),
          splitStamp: style('.ld-split-stamp'),
          splitStrip: style('.ld-strip:last-child'),
          word: style('.ld-w-in'),
          progressTimeline:
            document.querySelector('.ld-progress')?.getAttribute('data-timeline') ?? null,
          heroScreen:
            document
              .querySelector('.ld-hero .ld-phone-img[data-active]')
              ?.getAttribute('data-screen') ?? null,
          cycleNav: document.querySelector<HTMLElement>('.ld-cycle-nav')?.offsetParent ?? null,
          flowLine: style('.ld-flow-line'),
          tile: style('#privacy .ld-tile'),
          pause: document.querySelector<HTMLElement>('.ld-ticker-btn')?.offsetParent ?? null,
        };
      });
      expect(states.heading?.opacity).toBe('1');
      expect(states.heading?.anim).toBe('none');
      expect(states.fill?.opacity).toBe('1');
      expect(states.fill?.transform).toMatch(/^matrix\(0\.432/);
      expect(states.stamp?.opacity).toBe('1');
      expect(states.strike).not.toMatch(/matrix\(0, /);
      expect(states.ticker?.anim).toBe('none');
      // The receipt split is not pinned and shows its final state: settled heading,
      // stamps on, strips apart, nothing animating.
      expect(states.splitHeight).toBeLessThan(2 * (page.viewportSize()?.height ?? 900));
      expect(states.splitSettled?.opacity).toBe('1');
      expect(states.splitSettled?.anim).toBe('none');
      expect(states.splitStamp?.opacity).toBe('1');
      expect(states.splitStamp?.anim).toBe('none');
      expect(states.splitStrip?.transform).not.toBe('none');
      expect(states.word?.opacity).toBe('1');
      expect(states.word?.transform).toBe('none');
      // The progress line falls back to the scroll listener (no CSS animation).
      expect(states.progressTimeline).toBeNull();
      // The hero phone shows Home, statically, with no cycle control.
      expect(states.heroScreen).toBe('home');
      expect(states.cycleNav).toBeNull();
      // The data-flow lines are still, and tiles sit in their final state.
      expect(states.flowLine?.anim).toBe('none');
      expect(states.tile?.opacity).toBe('1');
      expect(states.tile?.transform).toBe('none');
      // The pause control is not needed when nothing moves.
      expect(states.pause).toBeNull();
      expect(await horizontalOverflow(page)).toBe(0);
    });
  }

  test('unknown routes show a not-found page', async ({ page }) => {
    await page.goto('/does-not-exist');
    await expect(page.getByRole('heading', { level: 1, name: 'Page not found' })).toBeVisible();
  });

  test('theme and language preferences apply and persist', async ({ page }) => {
    await page.goto('/sign-in');
    await page.getByRole('button', { name: 'Display and language' }).click();
    await page.getByRole('menuitemradio', { name: 'Dark' }).click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');

    await page.getByRole('button', { name: 'Display and language' }).click();
    await page.getByRole('menuitemradio', { name: 'हिन्दी' }).click();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('साइन इन करें');
    await expect(page.locator('html')).toHaveAttribute('lang', 'hi');

    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('साइन इन करें');
  });

  test('protected pages send anonymous visitors to sign in', async ({ page }) => {
    await page.goto('/settings/security');
    await expect(page).toHaveURL(/\/sign-in$/);
  });

  test('the sign-up currency picker uses GET /currencies and hides retired currencies', async ({
    page,
  }) => {
    await page.goto('/sign-up');
    const currency = page.getByLabel('Main currency');
    await expect(currency).toBeEnabled();
    const offered = await currency
      .locator('option')
      .evaluateAll((options) => options.map((option) => (option as HTMLOptionElement).value));
    expect(offered).toContain('INR');
    expect(offered).toContain('EUR');
    expect(offered).not.toContain('BGN'); // retired 2026-01-01, replaced by EUR
  });
});
