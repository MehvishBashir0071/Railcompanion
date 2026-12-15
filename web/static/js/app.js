/**
 * RailCompanion Frontend Engine
 * Handles Authentication, Active Passenger Session, View Routing, and Dashboard State
 */

// 1. Pre-configured Demo Passenger Personas (for instant testing)
const DEMO_PERSONAS = {
  priya: {
    pnr: '8291038472',
    name: 'Priya Singh',
    age: 27,
    gender: 'F',
    trainNumber: '18102',
    trainName: 'Tata Muri Link Express',
    coachNumber: 'S1',
    berthNumber: 2,
    berthType: 'MB',
    coachClass: 'SL',
    fromStation: 'DLI',
    fromStationName: 'Old Delhi Junction',
    toStation: 'GAYA',
    toStationName: 'Gaya Junction',
    upcomingStop: 'Kanpur Central (CNB)',
    speed: '95 km/h',
    status: 'On-Time'
  },
  ramesh: {
    pnr: '2819482014',
    name: 'Ramesh Sharma',
    age: 68,
    gender: 'M',
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    coachNumber: 'S1',
    berthNumber: 3,
    berthType: 'UB',
    coachClass: 'SL',
    fromStation: 'JAT',
    fromStationName: 'Jammu Tawi',
    toStation: 'RNC',
    toStationName: 'Ranchi Junction',
    upcomingStop: 'Ambala Cantt (UMB)',
    speed: '102 km/h',
    status: 'On-Time'
  },
  ankit: {
    pnr: '4910284719',
    name: 'Ankit Verma',
    age: 24,
    gender: 'M',
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    coachNumber: 'S1',
    berthNumber: 1,
    berthType: 'LB',
    coachClass: 'SL',
    fromStation: 'LDH',
    fromStationName: 'Ludhiana Junction',
    toStation: 'CNB',
    toStationName: 'Kanpur Central',
    upcomingStop: 'Aligarh Junction (ALJN)',
    speed: '88 km/h',
    status: 'On-Time'
  }
};

// 1B. Pre-configured Demo Coach Assistant Profiles
const DEMO_ASSISTANTS = {
  rajesh: {
    staffId: 'ATT_S1_01',
    name: 'Rajesh Kumar',
    role: 'COACH_ATTENDANT',
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    coachNumber: 'S1',
    coachClass: 'Sleeper (SL)',
    shiftHours: '06:00 AM – 06:00 PM (12 hrs)',
  },
  akash: {
    staffId: 'ATT_B1_01',
    name: 'Akash Sharma',
    role: 'COACH_ATTENDANT',
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    coachNumber: 'B1',
    coachClass: '3-Tier AC (3A)',
    shiftHours: '06:00 AM – 06:00 PM (12 hrs)',
  },
};

// 1C. Pre-configured Demo TTE / Head TTE Profiles
const DEMO_TTES = {
  sharma: {
    tteId: 'TTE_SHARMA_S1',
    name: 'TTE R.K. Sharma',
    role: 'COACH_TTE',
    trainId: 1,
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    assignedCoaches: ['S1', 'S2'],
    coachesLabel: 'Coaches S1, S2',
    shiftHours: '06:00 AM – 06:00 PM (12 hrs)',
  },
  verma: {
    tteId: 'TTE_VERMA_B1',
    name: 'TTE S.K. Verma',
    role: 'COACH_TTE',
    trainId: 1,
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    assignedCoaches: ['B1', 'B2'],
    coachesLabel: 'Coaches B1, B2',
    shiftHours: '06:00 AM – 06:00 PM (12 hrs)',
  },
  head: {
    tteId: 'HEAD_TTE_18102',
    name: 'Head TTE A.K. Mishra',
    role: 'HEAD_TTE',
    trainId: 1,
    trainNumber: '18102',
    trainName: 'Jammu Tawi - Ranchi Express',
    assignedCoaches: ['ALL'],
    coachesLabel: 'All Coaches (Train Superintendent)',
    shiftHours: '06:00 AM – 06:00 PM (12 hrs)',
  },
};

// 2. Application State
const AppState = {
  currentPassenger: null,
  currentAssistant: null,
  currentTTE: null,
  loginRole: 'passenger',
  activeView: 'view-login'
};

// 3. View Routing Engine
function showView(viewId) {
  document.querySelectorAll('.view').forEach(el => {
    el.classList.remove('active');
  });

  const targetView = document.getElementById(viewId);
  if (targetView) {
    targetView.classList.add('active');
    AppState.activeView = viewId;
    sessionStorage.setItem('railcompanion_active_view', viewId);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }
}

// 4. Passenger Session Setup
function loginPassenger(passengerData) {
  AppState.currentPassenger = passengerData;
  localStorage.setItem('railcompanion_passenger', JSON.stringify(passengerData));

  // Update UI Elements across the Dashboard
  updateDashboardHeader();
  showView('view-services');
}

function logoutPassenger() {
  AppState.currentPassenger = null;
  AppState.currentAssistant = null;
  AppState.currentTTE = null;
  localStorage.removeItem('railcompanion_passenger');
  localStorage.removeItem('railcompanion_assistant');
  localStorage.removeItem('railcompanion_tte');
  sessionStorage.removeItem('railcompanion_active_view');
  const eftEl = document.getElementById('vr-eft-receipt');
  if (eftEl) eftEl.innerHTML = '';
  showView('view-login');
}

function loginAssistant(assistantData) {
  AppState.currentAssistant = assistantData;
  localStorage.setItem('railcompanion_assistant', JSON.stringify(assistantData));
  showView('view-assistant-portal');
  if (typeof window.initAssistantPortal === 'function') {
    window.initAssistantPortal(assistantData);
  }
}

function loginTTE(tteData) {
  AppState.currentTTE = tteData;
  localStorage.setItem('railcompanion_tte', JSON.stringify(tteData));
  showView('view-tte-portal');
  if (typeof window.initTTEPortal === 'function') {
    window.initTTEPortal(tteData);
  }
}

// 5. Update Dynamic Header & Welcome Banner
function updateDashboardHeader() {
  const p = AppState.currentPassenger || DEMO_PERSONAS.priya;

  // Top Nav updates
  const navTripBadge = document.getElementById('nav-trip-info');
  if (navTripBadge) {
    navTripBadge.textContent = `Active Trip: Train ${p.trainNumber} | Coach ${p.coachNumber}-${p.berthNumber}`;
  }

  const navUserName = document.getElementById('nav-user-name');
  if (navUserName) {
    // Show first name
    const firstName = p.name.split(' ')[0];
    navUserName.textContent = firstName;
  }

  // Welcome Banner updates
  const welcomeHeading = document.getElementById('welcome-heading');
  if (welcomeHeading) {
    const firstName = p.name.split(' ')[0];
    welcomeHeading.textContent = `Welcome back, ${firstName}.`;
  }

  const upcomingStop = document.getElementById('hero-upcoming-stop');
  if (upcomingStop) {
    upcomingStop.textContent = p.upcomingStop;
  }

  const heroSpeed = document.getElementById('hero-speed');
  if (heroSpeed) {
    heroSpeed.textContent = p.speed;
  }
}

// 6. Navigate to Feature Subpages
function navigateToService(serviceKey) {
  // Map of service keys to view IDs
  const serviceViews = {
    'splitroute': 'view-splitroute',
    'berthswap': 'view-berthswap',
    'coachassist': 'view-coachassist',
    'vacantradar': 'view-vacantradar'
  };

  const targetViewId = serviceViews[serviceKey];
  if (targetViewId) {
    showView(targetViewId);
  }
}

// 7. Initialize DOM Event Listeners
document.addEventListener('DOMContentLoaded', () => {
  // Check if TTE, assistant, or passenger already logged in
  const savedTTE = localStorage.getItem('railcompanion_tte');
  const savedAssistant = localStorage.getItem('railcompanion_assistant');
  const saved = localStorage.getItem('railcompanion_passenger');
  if (savedTTE) {
    try {
      const t = JSON.parse(savedTTE);
      AppState.currentTTE = t;
      showView('view-tte-portal');
      setTimeout(() => {
        if (typeof window.initTTEPortal === 'function') window.initTTEPortal(t);
      }, 0);
    } catch (e) {
      showView('view-login');
    }
  } else if (savedAssistant) {
    try {
      const a = JSON.parse(savedAssistant);
      AppState.currentAssistant = a;
      showView('view-assistant-portal');
      setTimeout(() => {
        if (typeof window.initAssistantPortal === 'function') window.initAssistantPortal(a);
      }, 0);
    } catch (e) {
      showView('view-login');
    }
  } else if (saved) {
    try {
      AppState.currentPassenger = JSON.parse(saved);
      updateDashboardHeader();
      const savedView = sessionStorage.getItem('railcompanion_active_view');
      const allowedViews = ['view-services', 'view-splitroute', 'view-berthswap', 'view-coachassist', 'view-vacantradar'];
      showView(allowedViews.includes(savedView) ? savedView : 'view-services');
    } catch (e) {
      showView('view-login');
    }
  } else {
    showView('view-login');
  }

  // Role Switcher Tabs (Passenger vs Coach Assistant vs TTE)
  const tabPassenger = document.getElementById('tab-role-passenger');
  const tabAssistant = document.getElementById('tab-role-assistant');
  const tabTTE = document.getElementById('tab-role-tte');
  const demoPassengerBox = document.getElementById('demo-passenger-box');
  const demoAssistantBox = document.getElementById('demo-assistant-box');
  const demoTTEBox = document.getElementById('demo-tte-box');
  const loginHeading = document.getElementById('login-heading');
  const loginSubheading = document.getElementById('login-subheading');
  const loginUserInput = document.getElementById('login-username');
  const loginPwdInput = document.getElementById('login-password');

  function setLoginTab(role) {
    AppState.loginRole = role;
    if (tabPassenger) tabPassenger.classList.toggle('active', role === 'passenger');
    if (tabAssistant) tabAssistant.classList.toggle('active', role === 'assistant');
    if (tabTTE) tabTTE.classList.toggle('active', role === 'tte');
    if (demoPassengerBox) demoPassengerBox.style.display = role === 'passenger' ? '' : 'none';
    if (demoAssistantBox) demoAssistantBox.style.display = role === 'assistant' ? '' : 'none';
    if (demoTTEBox) demoTTEBox.style.display = role === 'tte' ? '' : 'none';

    if (role === 'passenger') {
      if (loginHeading) loginHeading.textContent = 'Login to Your Account';
      if (loginSubheading) loginSubheading.textContent = 'Continue your rail journey with ease';
      if (loginUserInput) loginUserInput.value = 'Priya Singh';
      if (loginPwdInput) loginPwdInput.value = 'passenger123';
    } else if (role === 'assistant') {
      if (loginHeading) loginHeading.textContent = 'Coach Assistant Login';
      if (loginSubheading) loginSubheading.textContent = 'Access your assigned coach duty & passenger tickets';
      if (loginUserInput) loginUserInput.value = 'Rajesh Kumar (ATT_S1_01)';
      if (loginPwdInput) loginPwdInput.value = 'staffduty@18102';
    } else if (role === 'tte') {
      if (loginHeading) loginHeading.textContent = 'TTE / Head TTE Login';
      if (loginSubheading) loginSubheading.textContent = 'Monitor SLA-breached alerts & warn coach assistants';
      if (loginUserInput) loginUserInput.value = 'TTE R.K. Sharma (TTE_SHARMA_S1)';
      if (loginPwdInput) loginPwdInput.value = 'tteduty@18102';
    }
  }

  if (tabPassenger) tabPassenger.addEventListener('click', () => setLoginTab('passenger'));
  if (tabAssistant) tabAssistant.addEventListener('click', () => setLoginTab('assistant'));
  if (tabTTE) tabTTE.addEventListener('click', () => setLoginTab('tte'));

  // Login Form Submission
  const loginForm = document.getElementById('login-form');
  if (loginForm) {
    loginForm.addEventListener('submit', (e) => {
      e.preventDefault();
      const userInput = document.getElementById('login-username').value.trim();

      if (AppState.loginRole === 'assistant') {
        const matched = userInput.toLowerCase().includes('akash')
          ? DEMO_ASSISTANTS.akash
          : DEMO_ASSISTANTS.rajesh;
        loginAssistant(matched);
        return;
      }

      if (AppState.loginRole === 'tte') {
        const lower = userInput.toLowerCase();
        const matched = lower.includes('verma')
          ? DEMO_TTES.verma
          : lower.includes('head') || lower.includes('mishra')
            ? DEMO_TTES.head
            : DEMO_TTES.sharma;
        loginTTE(matched);
        return;
      }

      // Check if user entered a known demo persona name, or default to Priya
      let matchedPersona = DEMO_PERSONAS.priya;
      if (userInput.toLowerCase().includes('ramesh')) {
        matchedPersona = DEMO_PERSONAS.ramesh;
      } else if (userInput.toLowerCase().includes('ankit')) {
        matchedPersona = DEMO_PERSONAS.ankit;
      } else if (userInput) {
        // Custom name entered
        matchedPersona = {
          ...DEMO_PERSONAS.priya,
          name: userInput
        };
      }
      loginPassenger(matchedPersona);
    });
  }

  // Quick Persona Buttons (Passenger)
  document.querySelectorAll('[data-persona]').forEach(btn => {
    btn.addEventListener('click', () => {
      const personaKey = btn.getAttribute('data-persona');
      if (DEMO_PERSONAS[personaKey]) {
        loginPassenger(DEMO_PERSONAS[personaKey]);
      }
    });
  });

  // Quick Assistant Buttons
  document.querySelectorAll('[data-assistant]').forEach(btn => {
    btn.addEventListener('click', () => {
      const key = btn.getAttribute('data-assistant');
      if (DEMO_ASSISTANTS[key]) {
        loginAssistant(DEMO_ASSISTANTS[key]);
      }
    });
  });

  // Quick TTE Buttons
  document.querySelectorAll('[data-tte]').forEach(btn => {
    btn.addEventListener('click', () => {
      const key = btn.getAttribute('data-tte');
      if (DEMO_TTES[key]) {
        loginTTE(DEMO_TTES[key]);
      }
    });
  });

  const staffLogoutBtn = document.getElementById('staff-logout-btn');
  if (staffLogoutBtn) {
    staffLogoutBtn.addEventListener('click', logoutPassenger);
  }

  const tteLogoutBtn = document.getElementById('tte-logout-btn');
  if (tteLogoutBtn) {
    tteLogoutBtn.addEventListener('click', logoutPassenger);
  }

  // Login with IRCTC
  const btnIRCTC = document.getElementById('btn-irctc-login');
  if (btnIRCTC) {
    btnIRCTC.addEventListener('click', () => {
      loginPassenger(DEMO_PERSONAS.priya);
    });
  }

  // Password Visibility Toggle
  const btnTogglePwd = document.getElementById('btn-toggle-pwd');
  const pwdInput = document.getElementById('login-password');
  if (btnTogglePwd && pwdInput) {
    btnTogglePwd.addEventListener('click', () => {
      const isPwd = pwdInput.type === 'password';
      pwdInput.type = isPwd ? 'text' : 'password';
      btnTogglePwd.setAttribute('aria-label', isPwd ? 'Hide password' : 'Show password');
    });
  }

  // Logout Button
  const btnLogout = document.getElementById('btn-logout');
  if (btnLogout) {
    btnLogout.addEventListener('click', () => {
      logoutPassenger();
    });
  }

  // Service Card Open Buttons
  document.querySelectorAll('[data-service-target]').forEach(btn => {
    btn.addEventListener('click', () => {
      const serviceKey = btn.getAttribute('data-service-target');
      navigateToService(serviceKey);
    });
  });

  // Back to Services Buttons from sub-pages
  document.querySelectorAll('.btn-back-services').forEach(btn => {
    btn.addEventListener('click', () => {
      showView('view-services');
    });
  });
});
