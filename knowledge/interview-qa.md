# Interview Q&A

## Tell me about yourself and your background as a hands-on engineering leader.

<!-- evidence-id: qa-introduction -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

My October 2026 CV describes me as an engineering manager, technical lead and principal engineer with 8+ years of engineering experience. I have worked across cloud platforms, authentication, SME banking, e-commerce and government technology. I combine hands-on backend engineering and architecture with people leadership, mentoring and delivery.

My strongest examples are GCC 2.0 at GovTech Singapore, a whole-of-government multi-cloud platform, and Sellr.live at BoomTownCharlie, a live-commerce product delivered under severe business and time constraints. At SPH Media I have led cloud and authentication platform work; at DBS I worked on SME banking backend systems. I also completed an MBA in Change & Leadership Management and a Bachelor of Information Technology.

For an Engineering Manager / Senior Software Engineer role, this background is relevant because I can discuss both technical trade-offs and how a team delivers reliable software. The CV snapshot reports 8+ years; it does not establish exact per-technology experience durations.

Related evidence: cv-summary, cv-govtech, cv-boomtowncharlie, cv-sph-media, cv-dbs, cv-education.

## How do you resolve a conflict between two engineers who disagree on a technical decision?

<!-- evidence-id: qa-conflict-resolution -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

I resolve team disagreements based on data, regardless of whose proposed decision it is. Data speaks louder than opinions, seniority or personal preferences. The final decision should be based on what is best for the product.

I want both people to have a fair opportunity to explain their reasoning. I would clarify the decision we are trying to make, agree on the evaluation criteria, and compare the alternatives against evidence such as measured performance, reliability, maintainability, delivery cost, user impact and operational risk. If existing data is insufficient, I would propose a small experiment or proof of concept. For a fintech product, safety, security and correctness are hard constraints; a speed improvement does not justify an unsafe solution.

Once there is sufficient evidence, I would make or facilitate a decision, communicate the rationale, and document it so the team can move forward together. Where the evidence remains inconclusive, I would make the best reversible decision with explicit assumptions and a review date. This is my stated conflict-resolution philosophy, not an account of a specific historical disagreement.

## What is your greatest professional achievement? Which project are you most proud of?

<!-- evidence-id: qa-greatest-achievement -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

I have two greatest professional achievements, for different reasons.

The first is GCC 2.0 (Government on Commercial Cloud) at GovTech Singapore. My team and I built it from scratch in collaboration with AWS, Microsoft Azure, Google Cloud Platform and Alibaba Cloud teams to support cloud-resource provisioning for government agencies. It was technically demanding because existing resources had to be migrated and the platform needed to support government data-centre resource provisioning as well. It went live and, according to my account, handles around 10,000 requests per minute.

The second is Sellr.live at BoomTownCharlie. During COVID-19, the company's out-of-home advertising business was severely affected. With a team of five engineers, we built a live-commerce and inventory-management platform in a compressed timeframe, releasing a base after one month, completing the working platform after three months and reaching full go-live after four months. I attribute the company's avoidance of bankruptcy to this product; my CV also describes the pivot to profitability.

GCC demonstrates technical complexity and cross-organisation collaboration. Sellr.live demonstrates urgent product delivery, adaptability and business impact. Both are team achievements, not individual-only accomplishments.

Related evidence: cv-govtech, cv-boomtowncharlie, qa-gcc-delivery, qa-sellr-delivery.

## Tell me about GCC 2.0 and the most technically difficult platform you have built.

<!-- evidence-id: qa-gcc-delivery -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

Government on Commercial Cloud (GCC 2.0) was a GovTech Singapore platform intended to enable government agencies to obtain cloud resources through a common platform. My team and I built GCC 2.0 from scratch. We collaborated with the respective teams at AWS, Azure, GCP and Alibaba Cloud rather than treating the cloud providers as interchangeable vendors.

The most tedious and difficult work involved migrating existing resources and adding support for government data-centre resource provisioning through the same system. The challenge was not merely building a portal; it was delivering a platform across different environments while dealing with existing resources and government requirements.

GCC 2.0 went live and handles around 10,000 requests per minute, based on my account. My CV additionally states that the platform served 150+ agencies, improved agency onboarding speed by 7× and reduced incidents by 35%. My CV describes my role as Software Engineer — Cloud Platform Lead, including a de facto technical lead role.

The 10,000 RPM figure is a candidate-reported throughput figure; the measurement window, peak versus sustained load, request mix and hardware are not specified. It is not transactions per second, and it should not be presented as a benchmark reproduced by this assessment.

Related evidence: cv-govtech.

## How did you work with multiple cloud service providers and government stakeholders?

<!-- evidence-id: qa-gcc-collaboration -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

During GCC 2.0, my team collaborated directly with the respective cloud-provider teams at AWS, Azure, GCP and Alibaba Cloud to build a common platform for issuing resources to government agencies. The work involved different cloud environments, existing resource migration and support for the government's own data-centre resource provisioning.

My CV also records direct collaboration with agency stakeholders to translate cloud governance requirements into platform features and manage competing priorities across 150+ organisational units. I took a de facto technical lead role and helped establish engineering standards.

A key lesson from this project is the importance of coordinating engineering decisions across organisational boundaries. A platform cannot succeed if each integration or stakeholder is treated independently of the shared product goal. The actual provider-specific API contracts, migration strategy and internal approval processes are not documented in this knowledge source. I would explain those details only if I supplied verified information about them.

Related evidence: cv-govtech, qa-gcc-delivery.

## Tell me about Sellr.live, a challenging deadline, or a product you built from scratch.

<!-- evidence-id: qa-sellr-delivery -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

BoomTownCharlie was an out-of-home advertising business severely affected by COVID-19. We needed a new product quickly to help the company survive. Sellr.live was a complete e-commerce and inventory-management system for live-stream sellers, supporting the fulfilment process from merchant to consumer.

I worked with a team of five engineers in a combined lead engineer and engineering manager role. We faced a three-month deadline to build a working platform and continuously changing stakeholder requirements. We used Extreme Programming (XP), released an initial base after one month, onboarded merchants and delivered additional features in small releases while responding to stakeholder feedback.

The platform was completely working after three months. Full go-live was after four months. The one-month base release was an incremental release, not the full product launch. These three milestones describe different delivery stages and reconcile the CV's four-month zero-to-production statement.

I credit Sellr.live with saving the company from bankruptcy; the CV describes a pivot to profitability. These are candidate-reported business outcomes, not audited financial results. I am proud of the speed, team adaptability and commercial relevance of what we delivered.

Related evidence: cv-boomtowncharlie.

## Why did you use Extreme Programming for Sellr.live? How did you handle changing requirements?

<!-- evidence-id: qa-sellr-xp -->
**Source classification:** Candidate-provided account, supplemented by the October 2026 CV where identified. This is real professional background; distinguish reported outcomes from independently verified measurements.

Sellr.live had an urgent business purpose: BoomTownCharlie needed a new product during COVID-19, when its out-of-home advertising business was severely affected. The project had a five-engineer team, a three-month target for a complete working platform and stakeholder requirements that changed frequently.

We used Extreme Programming (XP) to manage that uncertainty. Instead of waiting until the entire system was ready, we released a base in one month, onboarded merchants and continued to deliver features through small releases. The platform was completely working after three months and reached full go-live after four months. My CV reports that introducing CI/CD and adopting XP reduced the release cycle from two weeks to three days.

This example demonstrates the value of short feedback cycles and adapting delivery to actual product needs. It does not establish that every XP practice (for example, test-driven development on every feature) was used; those specifics are not documented here.

Related evidence: cv-boomtowncharlie, qa-sellr-delivery.

## What did you lead at SPH Media? Describe your authentication and platform engineering experience.

<!-- evidence-id: qa-sph-platform -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

My CV describes my role at SPH Media as Engineering Lead — Cloud & Auth Platform, with the role recorded as ongoing in the October 2026 snapshot. I mentored and guided a team of four engineers and set technical direction through ADRs, coding standards and infrastructure-as-code practices.

I led the design and delivery of a Go Auth Service consolidating six legacy APIs. The CV attributes a 40% reduction in authentication latency, 22% lower infrastructure cost and savings of 160+ engineering hours per month to that work. It also describes a Zero Trust authentication framework with Okta, Ory IDP, OAuth2/OIDC and SAML supporting SSO and MFA for 2M+ subscribers and 500+ corporate clients.

The CV records Terraform adoption across three product teams and a 55% reduction in deployment time. These figures are CV-reported outcomes. Do not infer transaction-level access, bank authentication experience, or details about production credentials or internal endpoints from this work.

Related evidence: cv-sph-media.

## What is your banking or fintech experience, and how does it relate to this role?

<!-- evidence-id: qa-banking-experience -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

At DBS Bank I worked as a Senior Software Engineer on the SME Banking Platform from October 2020 to October 2021, according to my CV. The platform handled 50,000+ daily transactions. I was a technical point of contact for cross-team integration and coordinated API design across 12 internal banking systems.

The CV describes a migration of four legacy databases to a MySQL cluster with zero downtime, a full rollback strategy and a 3× improvement in query performance. It also records improved engineering quality through code reviews and automated testing, with regression issues reduced by over 30% and customer data processing time reduced by 25%.

My wider experience includes authentication and identity at SPH Media, multi-cloud governance and billing at GovTech, and payment-gateway integrations in e-commerce at Florence Appeal. These provide relevant perspectives on reliability, security, integrations and delivery. However, the sources do not establish that I have previously built a core banking ledger, operated a payment processor or owned regulated financial risk policies.

Related evidence: cv-dbs, cv-sph-media, cv-govtech, cv-florence-appeal.

## Why do your Bhutan consulting dates overlap with GovTech and SPH Media?

<!-- evidence-id: qa-bhutan-engagement -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

The Royal Government of Bhutan engagement was a side freelance consulting role, not a replacement for my main employment. The CV records September 2023 to May 2024, overlapping the end of GovTech and the beginning of SPH Media. I clarified that the overlap was intentional and that the engagement was remote.

The work concerned modernisation of the national Tax Management System. The CV describes the role as Principal Technical Consultant & Project Lead, a phased migration from monolithic PHP to Spring Boot microservices on Kubernetes, engineering governance and improvements in uptime from 97.5% to 99.9%.

The concurrent months must not be counted twice when calculating elapsed career duration. Do not infer the number of weekly hours, contract terms, or employer permissions from this record; they are not provided.

Related evidence: cv-bhutan, cv-timeline.

## How many engineers have you led and what is your people-management experience?

<!-- evidence-id: qa-people-leadership -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

The CV headline states 10+ engineers led across the candidate's background; it does not mean 10+ concurrent direct reports. At BoomTownCharlie I managed a team of five engineers as a lead engineer and engineering manager. At SPH Media I mentored and guided a team of four engineers, conducting weekly 1:1s, quarterly career development reviews and hands-on pairing sessions. At GovTech I mentored junior engineers through pair programming, code reviews and architecture walkthroughs.

The CV also lists team hiring and onboarding, performance management, career development planning, engineering standards and stakeholder communication as leadership competencies. It does not quantify the number of hires, direct reports across every role, promotions, performance improvement plans or team attrition.

The strongest supported answer combines hands-on technical leadership with people development and responsibility for engineering delivery, rather than claiming a larger management scope than documented.

Related evidence: cv-summary, cv-leadership-competencies, cv-sph-media, cv-boomtowncharlie, cv-govtech.

## Which programming languages, frameworks and cloud technologies do you know?

<!-- evidence-id: qa-technical-strengths -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

The CV lists Go, Java Spring Boot, Node.js and Python, plus REST, GraphQL, gRPC and microservices. The infrastructure and cloud expertise includes GCP, AWS, Azure, Terraform, Kubernetes, Docker and ArgoCD. It also lists authentication technologies such as Okta, Ory IDP, OAuth2, OIDC, SAML, IAM and Zero Trust, as well as CI/CD, observability and AI/ML infrastructure skills.

A concrete employer-specific example is the Go Auth Service at SPH Media. The Bhutan engagement involved a Spring Boot migration on Kubernetes. GCC 2.0 involved collaboration across multiple cloud providers. These are supported by their respective evidence chunks. Do not assign every listed skill to every employer or claim expertise in an unlisted technology just because it is commonly used in those domains.

Exact years of experience for individual languages, frameworks or platforms are not established by the CV. A verified skill timeline would be needed to answer that precisely.

Related evidence: cv-technical-expertise, cv-sph-media, cv-bhutan, cv-govtech.

## What evidence do you have of improving engineering quality and delivery?

<!-- evidence-id: qa-technical-debt-evidence -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

The CV provides several examples. At GovTech Singapore, I helped establish code review standards, automated testing frameworks with 85%+ coverage and CI/CD pipelines, with deployment time reduced by 60% and incidents by 35%. At DBS, I introduced automated testing and code review practices that reduced regression issues by over 30%. At BoomTownCharlie, I adopted XP and CI/CD, reducing the release cycle from two weeks to three days. At SPH Media, I drove adoption of Terraform and engineering standards, with deployment time reduced by 55%.

These outcomes support an evidence-based approach to engineering delivery and quality. They come from different projects and should not be combined into one metric or presented as a single intervention. They are CV-reported figures; the measurement methods and observation windows are not supplied.

Related evidence: cv-govtech, cv-dbs, cv-boomtowncharlie, cv-sph-media.

## How does your MBA relate to your engineering leadership?

<!-- evidence-id: qa-education-leadership -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

My academic background includes a Bachelor of Information Technology — Computing & Networking from James Cook University and an MBA in Change & Leadership Management from the University of Roehampton, completed in the period April 2024 to April 2025 according to the CV. The CV combines technical delivery, architecture, mentoring, stakeholder communication and change management.

For a role combining Engineering Manager and Senior Software Engineer responsibilities, the academic background complements technical experience by providing a management perspective. The CV does not identify specific MBA modules, dissertation topics, grades or a research specialisation, so those should not be invented.

Related evidence: cv-education, cv-summary, cv-leadership-competencies.

## How many years of Go, Kubernetes, Terraform or AI experience do you have? Have you built a production core banking ledger?

<!-- evidence-id: qa-experience-gaps -->
**Source classification:** Derived from the October 2026 CV. This is a source-based interview summary, not an additional independent record of the same achievement.

The October 2026 CV lists 8+ years of overall engineering experience and identifies relevant technologies and employer-specific examples. It does not give exact start and end dates for each technology. The overall career duration cannot be used as the duration of every individual skill.

The DBS SME banking experience and Florence Appeal payment-gateway integration are documented, but the available CV does not establish prior ownership of a production double-entry ledger, payment settlement engine, AML/KYC system, or a particular regulated fintech control. Lack of documentation is not proof that the candidate has never worked on a topic. The correct answer is that the specific experience cannot be established from the available evidence.

A hypothetical design answer may demonstrate knowledge of such systems, but must never be presented as a historical project or measured achievement. Similarly, no specific real failure or difficult personnel incident should be invented without a candidate-supplied account.

Related evidence: cv-summary, cv-technical-expertise, cv-dbs, cv-florence-appeal.
