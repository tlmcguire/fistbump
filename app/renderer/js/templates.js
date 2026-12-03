// Short message templates for each stage, filled from the job. Plain text, ready to paste into an email.
window.Templates = (() => {
  const role = job => job?.position_title || "the role";
  const company = job => job?.company_name || "your team";
  const BY_STATUS = {
    Applied: job => `Subject: Following up on my ${role(job)} application\n\nHello,\n\nI applied for the ${role(job)} role at ${company(job)} and wanted to check in. I remain very interested and would be glad to share anything that helps with your review.\n\nThank you for your time.`,
    Interviewing: job => `Subject: Thank you for speaking with me\n\nHello,\n\nThank you for taking the time to talk about the ${role(job)} role at ${company(job)}. I enjoyed learning more about the team and am still excited about the work. Please let me know if I can send anything further.\n\nBest regards`,
    Offered: job => `Subject: Thank you for the offer\n\nHello,\n\nThank you for offering me the ${role(job)} position at ${company(job)}. I am glad to have the chance. May I have until [date] to give you my answer, and could you send the offer details in writing?\n\nBest regards`,
  };
  //The template for a stage, or "" for a stage with none (Saved, Rejected)
  const forStatus = (status, job) => (BY_STATUS[status] ? BY_STATUS[status](job) : "");
  return {forStatus};
})();
