const { test, expect } = require('./fixtures');

// No view may run wider than the window, at the narrowest and a common wide size. A control pushed off the edge
// (as the Tailor toolbar once did) is invisible to every other test.
for (const width of [900, 1400]) {
  test(`no view overflows the window sideways at ${width}px`, async ({ window }) => {
    await window.setViewportSize({ width, height: 760 });
    const id = await window.evaluate(async () => {
      await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
      await window.api.resume.createExperience({ job_title: 'Research Assistant', company_name: 'Coastal University', start_date: '2022-01-01', skills: ['sql'], description: '- Wrote SQL reports' });
      return (await window.api.jobs.create({ source: 'pasted', position_title: 'Full-Stack Software Engineer, Signals', company_name: 'Zscaler',
        location: 'San Jose, CA', work_mode: 'Hybrid', raw_text: 'Role\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes' })).id;
    });
    const views = {
      home: () => window.App.go('home'), jobs: () => window.App.openTab('tab-find'), resume: () => window.App.go('resume'),
      tracker: () => window.App.go('tracker'), calendar: () => window.App.go('calendar'), list: () => window.App.go('list'),
      job: j => window.JobPage.open(j), tailor: j => window.Tailor.open(j, { back: { label: 'Full-Stack Software Engineer, Signals', go() {} } }),
    };
    const over = [];
    for (const [name] of Object.entries(views)) {
      await window.evaluate(([n, j]) => ({
        home: () => window.App.go('home'), jobs: () => window.App.openTab('tab-find'), resume: () => window.App.go('resume'),
        tracker: () => window.App.go('tracker'), calendar: () => window.App.go('calendar'), list: () => window.App.go('list'),
        job: () => window.JobPage.open(j),
        //Tailor's scripts load on demand; make sure they are ready before opening it.
        tailor: () => window.App.ensure('tailor').then(() => window.Tailor.open(j, { back: { label: 'Full-Stack Software Engineer, Signals', go() {} } })),
      })[n](), [name, id]);
      await window.waitForTimeout(700);
      const extra = await window.evaluate(() => {
        const wide = [...document.querySelectorAll('.app *')].filter(n => n.offsetParent && n.getBoundingClientRect().right > innerWidth + 1 && n.getBoundingClientRect().width > 0);
        return { page: document.documentElement.scrollWidth - innerWidth, first: wide[0]?.className || wide[0]?.tagName || '' };
      });
      if (extra.page > 0 || extra.first) over.push(`${name}: page +${extra.page}px, first element past the edge: ${extra.first}`);
    }
    expect(over).toEqual([]);
  });
}
